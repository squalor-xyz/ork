// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/source"
)

// waitStatusRun is one engine run a wake tick's status lists.
type waitStatusRun struct {
	ID, Item, State, Wait, Key string
	Dismissed                  bool
	Findings                   []source.EngineFinding
}

// waitWakeStep is one step of a project.wake reply from the fake.
type waitWakeStep struct {
	State   string   `json:"state"`
	Hash    string   `json:"hash,omitempty"`
	Subject string   `json:"subject,omitempty"`
	Files   int      `json:"files,omitempty"`
	Error   string   `json:"error,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Warning string   `json:"warning,omitempty"`
}

// waitWakeResult is a project.wake reply from the fake.
type waitWakeResult struct {
	Push     waitWakeStep `json:"push"`
	Tracking waitWakeStep `json:"tracking"`
	File     waitWakeStep `json:"file"`
	Refile   waitWakeStep `json:"refile"`
}

// waitFake is a daemon double on a real socket. It answers run.show from a
// list of replies (the last one repeats), and can send a snapshot.changed
// notice before each reply, as the daemon does when something changed.
type waitFake struct {
	t           *testing.T
	notify      bool                          // send a notice before each run.show reply
	notFound    bool                          // run.show says the run is unknown
	projects    []string                      // registered project names; default one, "p"
	runs        map[string][]string           // per project: "ID:state" engine runs that status lists
	detail      map[string][]waitStatusRun    // when set, status lists these runs instead of runs
	detailAfter map[string][]waitStatusRun    // when set, status lists these runs once run.show has replied at least once
	statusErr   string                        // status returns this message and no runs
	wakes       []waitWakeResult              // project.wake replies; the last one repeats
	wakeFail    int                           // when set, project.wake call number wakeFail and later ones return a daemon error
	slotWait    map[string]bool               // run ids whose resume waits for a slot
	afterRun    func(n int)                   // after the n-th run.show reply was written (one-based)
	perRun      map[string][]daemon.ShowReply // when set, run.show answers from the list of the run it names

	mu        sync.Mutex
	shows     []daemon.ShowReply
	showCalls int
	runCalls  map[string]int // run.show reads per run
	methods   []string       // every method the fake was called with, in order
	conn      *ipc.Conn      // the subscribed connection, to send a notice on
	connects  atomic.Int32
	subscribe []string // the focus of each subscribe call, joined
}

// readsOf is how many times run.show read the run.
func (f *waitFake) readsOf(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runCalls[id]
}

func (f *waitFake) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.showCalls
}

// wakeCalls is how many times project.wake was called.
func (f *waitFake) wakeCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, m := range f.methods {
		if m == "project.wake" {
			n++
		}
	}
	return n
}

// sawGit reports whether any method the fake saw was a git method.
func (f *waitFake) sawGit() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.methods {
		if strings.Contains(m, "git") {
			return true
		}
	}
	return false
}

func (f *waitFake) handle(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	f.mu.Lock()
	f.methods = append(f.methods, method)
	f.mu.Unlock()
	switch method {
	case "project.wake":
		f.mu.Lock()
		n := 0
		for _, m := range f.methods {
			if m == "project.wake" {
				n++
			}
		}
		wakes := f.wakes
		fail := f.wakeFail
		f.mu.Unlock()
		if fail > 0 && n >= fail {
			return nil, &ipc.Error{Code: "wake_failed", Message: "project p is gone"}
		}
		if len(wakes) == 0 {
			off := waitWakeStep{State: "off"}
			return waitWakeResult{Push: off, Tracking: off}, nil
		}
		return wakes[min(n-1, len(wakes)-1)], nil
	case daemon.MethodDaemonInfo:
		return daemon.DaemonInfoResult{BuildID: "current"}, nil
	case daemon.MethodProjectsList:
		names := f.projects
		if names == nil {
			names = []string{"p"}
		}
		var out daemon.ProjectsResult
		for _, n := range names {
			out.Projects = append(out.Projects, registry.Project{Name: n, Path: "/" + n})
		}
		return out, nil
	case daemon.MethodSubscribe:
		var p daemon.SubscribeParams
		json.Unmarshal(raw, &p)
		f.mu.Lock()
		f.subscribe = append(f.subscribe, strings.Join(p.Focus, ","))
		f.conn = ipc.ConnFrom(ctx)
		f.mu.Unlock()
		return nil, nil
	case daemon.MethodStatus:
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.statusErr != "" {
			return nil, &ipc.Error{Code: "status_failed", Message: f.statusErr}
		}
		var p daemon.StatusParams
		json.Unmarshal(raw, &p)
		var out daemon.StatusResult
		names := []string{p.Project}
		if p.Project == "" {
			names = f.projects
			if names == nil {
				names = []string{"p"}
			}
		}
		detail := f.detail
		if f.showCalls > 0 && f.detailAfter != nil {
			detail = f.detailAfter
		}
		for _, name := range names {
			ps := daemon.ProjectStatus{Name: name}
			if detail != nil {
				for _, r := range detail[name] {
					run := source.EngineRun{ID: r.ID, Item: r.Item, State: r.State, Wait: r.Wait, Key: r.Key, Dismissed: r.Dismissed, Findings: r.Findings, ResumeWaiting: f.slotWait[r.ID]}
					if run.ResumeWaiting {
						run.State, run.Pending = "paused", "question"
					}
					ps.EngineRuns = append(ps.EngineRuns, run)
				}
			} else {
				for _, r := range f.runs[name] {
					id, state, _ := strings.Cut(r, ":")
					run := source.EngineRun{ID: id, State: state, ResumeWaiting: f.slotWait[id]}
					if run.ResumeWaiting {
						run.State, run.Pending = "paused", "question"
					}
					ps.EngineRuns = append(ps.EngineRuns, run)
				}
			}
			for id, waiting := range f.slotWait {
				if waiting && !slices.ContainsFunc(ps.EngineRuns, func(r source.EngineRun) bool { return r.ID == id }) {
					ps.EngineRuns = append(ps.EngineRuns, source.EngineRun{ID: id, State: "paused", Pending: "question", ResumeWaiting: true})
				}
			}
			out.Projects = append(out.Projects, ps)
		}
		return out, nil
	case daemon.MethodRunShow:
		if f.notFound {
			return nil, &ipc.Error{Code: daemon.CodeNotFound, Message: "no run"}
		}
		if f.notify {
			if c := ipc.ConnFrom(ctx); c != nil {
				c.Notify(daemon.MethodSnapshotChanged, daemon.SnapshotChanged{Project: "p", Parts: []string{"runs"}})
			}
		}
		var p daemon.RunAction
		json.Unmarshal(raw, &p)
		f.mu.Lock()
		shows, n := f.shows, f.showCalls
		if f.perRun != nil {
			shows, n = f.perRun[p.Run], f.runCalls[p.Run]
		}
		if f.runCalls == nil {
			f.runCalls = map[string]int{}
		}
		f.runCalls[p.Run]++
		f.showCalls++
		reply := shows[min(n, len(shows)-1)]
		f.mu.Unlock()
		return reply, nil
	}
	return nil, &ipc.Error{Code: daemon.CodeUnknownMethod, Message: "unexpected " + method}
}

// serve starts the double on socket and returns what stops it and waits for it.
func (f *waitFake) serve(socket string) (stop func()) {
	f.t.Helper()
	l, err := ipc.Listen(socket)
	if err != nil {
		f.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s := &ipc.Server{
		Handler:   f.handle,
		OnConnect: func() { f.connects.Add(1) },
		AfterReply: func(method string) {
			if method != daemon.MethodRunShow || f.afterRun == nil {
				return
			}
			f.mu.Lock()
			n := f.showCalls
			f.mu.Unlock()
			f.afterRun(n)
		},
	}
	go func() { defer close(done); s.Serve(ctx, l) }()
	return func() { cancel(); <-done }
}

// waitSocket returns a socket path in a new short directory. It fails, and
// does not skip, when the temp directory is too long for a socket: a skipped
// wait test would pass the suite without testing anything.
func waitSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ow")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "w.sock")
	if len(socket) > ipc.MaxSocketPath {
		t.Fatalf("socket path %s is longer than %d bytes", socket, ipc.MaxSocketPath)
	}
	return socket
}

// waitNoDaemon is an App with no daemon behind its socket that fails the test
// if wait tries to start one.
func waitNoDaemon(t *testing.T) *App {
	return &App{
		Socket: waitSocket(t),
		Start:  func(context.Context) error { t.Error("wait started a daemon"); return nil },
	}
}

func newWaitFake(t *testing.T, shows ...daemon.ShowReply) (*waitFake, *App) {
	t.Helper()
	f := &waitFake{t: t, shows: shows}
	socket := waitSocket(t)
	t.Cleanup(f.serve(socket))
	// A long poll means only a notice, or a stop condition, ends a sleep.
	return f, &App{Socket: socket, BuildID: "current", WaitPoll: time.Hour}
}

// runWait runs ork wait with a short deadline, so a wait that never returns
// fails the test at once.
func runWait(t *testing.T, a *App, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	code = a.Run(ctx, append([]string{"wait"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

func waitShow(state string) daemon.ShowReply {
	return daemon.ShowReply{ID: "r1", Item: "S9", State: state}
}

func waitPause(kind, key string) daemon.ShowReply {
	r := waitShow("paused")
	r.Reason = "the reason"
	r.Next = "ork retry r1"
	r.Pending = &daemon.ShowPending{Kind: kind, State: "review", Role: "reviewer", Round: 1, Reason: "the reason", Key: key}
	return r
}

const untilList = "awaiting-approval,paused,stopped,landed"

func TestWaitReturnsWhenTheRunEntersAnUntilState(t *testing.T) {
	f, app := newWaitFake(t, waitShow("implement"), waitShow("implement"), waitShow("awaiting-approval"))
	f.notify = true
	code, out, errs := runWait(t, app, "r1", "--until", untilList)
	if code != ExitOK || out != "r1 awaiting-approval\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.calls(); n != 3 {
		t.Fatalf("run.show was read %d times, want 3: the two implement replies are not a stop", n)
	}
	if n := f.connects.Load(); n != 1 {
		t.Fatalf("%d connections, want one", n)
	}
}

func TestWaitIgnoresOutputTicks(t *testing.T) {
	shows := make([]daemon.ShowReply, 0, 12)
	for range 11 { // the first read and ten notices that change nothing
		shows = append(shows, waitShow("implement"))
	}
	shows = append(shows, waitPause("shape", ""))
	f, app := newWaitFake(t, shows...)
	f.notify = true
	code, out, errs := runWait(t, app, "r1")
	if code != ExitWaitChanged || !strings.HasPrefix(out, "r1 paused\n") || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.calls(); n != 12 {
		t.Fatalf("run.show was read %d times, want 12", n)
	}
}

func TestWaitQuestionPendingHasItsOwnExitCode(t *testing.T) {
	_, app := newWaitFake(t, waitPause("question", "area.topic"))
	// A question stops the wait even when --until does not name it.
	code, out, errs := runWait(t, app, "r1", "--until", "awaiting-approval")
	if code != ExitWaitQuestion || errs != "" {
		t.Fatalf("code %d, want %d; stdout %q, stderr %q", code, ExitWaitQuestion, out, errs)
	}
	for _, want := range []string{"r1 paused\n", "decision key: area.topic\n", "next: ork retry r1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestWaitStateChangedExitCode(t *testing.T) {
	f, app := newWaitFake(t, waitShow("implement"), waitShow("implement"), waitShow("review"))
	f.notify = true
	code, out, errs := runWait(t, app, "r1")
	if code != ExitWaitChanged || out != "r1 review\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.calls(); n != 3 {
		t.Fatalf("run.show was read %d times, want 3", n)
	}
}

func TestWaitNothingActive(t *testing.T) {
	oneLine := func(t *testing.T, code int, out, errs string, want ...string) {
		t.Helper()
		if code != ExitWaitNothingActive || out != "" || strings.Count(strings.TrimSuffix(errs, "\n"), "\n") != 0 || errs == "" {
			t.Fatalf("code %d, want %d; stdout %q, stderr %q", code, ExitWaitNothingActive, out, errs)
		}
		for _, w := range want {
			if !strings.Contains(errs, w) {
				t.Errorf("message %q lacks %q", errs, w)
			}
		}
	}
	t.Run("a run that is final", func(t *testing.T) {
		_, app := newWaitFake(t, waitShow("committed"))
		code, out, errs := runWait(t, app, "r1")
		oneLine(t, code, out, errs, "r1", "committed")
	})
	t.Run("a run the daemon does not know", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("implement"))
		f.notFound = true
		code, out, errs := runWait(t, app, "r9")
		oneLine(t, code, out, errs, "r9")
	})
	t.Run("a final run that never entered the until list", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("implement"), waitShow("committed"))
		f.notify = true
		code, out, errs := runWait(t, app, "r1", "--until", "landed")
		oneLine(t, code, out, errs, "r1", "committed")
	})
	t.Run("no unfinished run in the project", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("implement"))
		f.runs = map[string][]string{"p": {"r1:committed", "r2:stopped"}}
		code, out, errs := runWait(t, app)
		oneLine(t, code, out, errs, "p")
		if n := f.calls(); n != 0 {
			t.Errorf("run.show was read %d times for a project with no unfinished run", n)
		}
	})
}

func TestWaitTimeout(t *testing.T) {
	f, app := newWaitFake(t, waitShow("implement"))
	start := time.Now()
	code, out, errs := runWait(t, app, "r1", "--timeout", "50ms")
	if code != ExitWaitTimeout || out != "" || !strings.Contains(errs, "r1") || !strings.Contains(errs, "implement") {
		t.Fatalf("code %d, want %d; stdout %q, stderr %q", code, ExitWaitTimeout, out, errs)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("took %v for a 50ms timeout", took)
	}
	if n := f.calls(); n != 1 {
		t.Fatalf("run.show was read %d times, want 1", n)
	}
}

func TestWaitJSONPrintsTheNewState(t *testing.T) {
	_, app := newWaitFake(t, waitPause("shape", ""))
	code, out, errs := runWait(t, app, "r1", "--until", "paused", "--json")
	if code != ExitOK || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var got map[string]any
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than the JSON object:\n%s", out)
	}
	pending, _ := got["pending"].(map[string]any)
	want := map[string]any{"run": "r1", "item": "S9", "state": "paused", "reason": "the reason", "next": "ork retry r1"}
	if len(got) != len(want)+1 || len(pending) != 1 || pending["kind"] != "shape" {
		t.Fatalf("fields %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestWaitJSONFailureIsAnErrorObject(t *testing.T) {
	_, app := newWaitFake(t, waitShow("implement"))
	code, out, _ := runWait(t, app, "r1", "--timeout", "30ms", "--json")
	var got struct {
		Error ipc.Error `json:"error"`
	}
	mustJSON(t, out, &got)
	if code != ExitWaitTimeout || got.Error.Code != "timeout" || !strings.Contains(got.Error.Message, "implement") {
		t.Fatalf("code %d, stdout %s", code, out)
	}
}

func TestWaitUntilRejectsAnUnknownState(t *testing.T) {
	for _, until := range []string{"bogus", "paused,bogus", "committed", "paused,,stopped", "", "paused,failed"} {
		t.Run(until, func(t *testing.T) {
			code, out, errs := runWait(t, waitNoDaemon(t), "r1", "--until", until)
			if code != ExitUsage || out != "" {
				t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
			}
			for _, state := range RunEventStates {
				if !strings.Contains(errs, state) {
					t.Errorf("stderr lacks the valid state %q:\n%s", state, errs)
				}
			}
		})
	}
}

// failed is not on the list for now (adj 247, cli.wait-failed-state): a run.show
// reply does not say whether a ledger run ended with outcome fail, and ork ends
// its own ledger runs only with pass or stopped. S311 can add it later. Until
// then it is an unknown state and the valid list does not offer it.
func TestWaitHasNoFailedState(t *testing.T) {
	if want := []string{"question", "awaiting-approval", "paused", "stopped", "landed"}; !slices.Equal(RunEventStates, want) {
		t.Fatalf("RunEventStates = %q, want %q", RunEventStates, want)
	}
	code, out, errs := runWait(t, waitNoDaemon(t), "r1", "--until", "paused,failed")
	if code != ExitUsage || out != "" || !strings.Contains(errs, `unknown state "failed"`) || strings.Contains(errs, "valid states: question, awaiting-approval, paused, stopped, landed, failed") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitAlreadyInAnUntilStateReturnsAtOnce(t *testing.T) {
	f, app := newWaitFake(t, waitShow("awaiting-approval"))
	start := time.Now()
	code, out, _ := runWait(t, app, "r1", "--until", untilList)
	if code != ExitOK || out != "r1 awaiting-approval\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("took %v", took)
	}
	if n := f.calls(); n != 1 {
		t.Fatalf("run.show was read %d times, want 1", n)
	}
}

func TestWaitReadsAgainWhenNoNoticeComes(t *testing.T) {
	// The daemon may not send a notice for every change: the wait reads again
	// on its own poll.
	f, app := newWaitFake(t, waitShow("implement"), waitShow("awaiting-approval"))
	app.WaitPoll = 10 * time.Millisecond
	code, out, _ := runWait(t, app, "r1", "--until", untilList)
	if code != ExitOK || out != "r1 awaiting-approval\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
	if n := f.calls(); n != 2 {
		t.Fatalf("run.show was read %d times, want 2", n)
	}
}

func TestWaitReconnectsAfterADaemonRestart(t *testing.T) {
	// Three daemons in a row on one socket. The wait reads the first, loses
	// it, reads the second after one retry, loses that too (a drop after a
	// good read is a new drop, with its own retry), and ends on the third.
	daemons := []*waitFake{
		{t: t, shows: []daemon.ShowReply{waitShow("implement")}},
		{t: t, shows: []daemon.ShowReply{waitShow("review")}},
		{t: t, shows: []daemon.ShowReply{waitShow("awaiting-approval")}},
	}
	socket := waitSocket(t)
	answered := make([]chan struct{}, len(daemons)-1) // daemon i has answered once
	up := make([]chan struct{}, len(daemons)-1)       // daemon i+1 is serving
	for i := range answered {
		ch, once := make(chan struct{}), new(sync.Once)
		answered[i], up[i] = ch, make(chan struct{})
		daemons[i].afterRun = func(int) { once.Do(func() { close(ch) }) }
	}
	var mu sync.Mutex
	stops := make([]func(), len(daemons))
	stops[0] = daemons[0].serve(socket)
	started := make(chan int, len(daemons)) // the wait asked for a daemon to be started
	var starts atomic.Int32
	quit := make(chan struct{})
	var controller sync.WaitGroup
	t.Cleanup(func() {
		close(quit)
		controller.Wait()
		for _, stop := range stops {
			if stop != nil {
				stop()
			}
		}
	})
	controller.Add(1)
	go func() {
		defer controller.Done()
		for i := range answered {
			select {
			case <-answered[i]:
			case <-quit:
				return
			}
			mu.Lock()
			stop := stops[i]
			mu.Unlock()
			stop() // the daemon ends and every connection with it
			// The next daemon stays down until the wait asks for it, so the
			// wait cannot find it up by chance.
			select {
			case <-started:
			case <-quit:
				return
			}
			serving := daemons[i+1].serve(socket)
			mu.Lock()
			stops[i+1] = serving
			mu.Unlock()
			close(up[i])
		}
	}()
	app := &App{Socket: socket, BuildID: "current", WaitPoll: time.Hour, StartWait: 3 * time.Second, PollEvery: time.Millisecond,
		Start: func(context.Context) error {
			n := int(starts.Add(1)) - 1
			started <- n
			<-up[n]
			return nil
		}}
	code, out, errs := runWait(t, app, "r1", "--until", untilList)
	if code != ExitOK || out != "r1 awaiting-approval\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if starts.Load() != 2 {
		t.Errorf("the wait asked for %d daemon starts, want 2: one retry per drop", starts.Load())
	}
	for i, d := range daemons {
		if n := d.connects.Load(); n != 1 {
			t.Errorf("daemon %d had %d connections, want 1", i, n)
		}
	}
}

func TestWaitSubscribesToTheRegisteredProjects(t *testing.T) {
	f, app := newWaitFake(t, waitShow("awaiting-approval"))
	f.projects = []string{"alpha", "beta"}
	if code, _, errs := runWait(t, app, "r1", "--until", untilList); code != ExitOK {
		t.Fatalf("code %d, stderr %q", code, errs)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.subscribe) != 1 || f.subscribe[0] != "alpha,beta" {
		t.Fatalf("subscribed %q, want one call for alpha,beta", f.subscribe)
	}
}

func TestWaitLandedIsACommittedRunThatLanded(t *testing.T) {
	landed := waitShow("committed")
	landed.Landed = true
	t.Run("landed", func(t *testing.T) {
		_, app := newWaitFake(t, landed)
		code, out, _ := runWait(t, app, "r1", "--until", "landed")
		if code != ExitOK || out != "r1 landed\n" {
			t.Fatalf("code %d, stdout %q", code, out)
		}
	})
	t.Run("committed only", func(t *testing.T) {
		_, app := newWaitFake(t, waitShow("committed"))
		code, out, errs := runWait(t, app, "r1", "--until", "landed")
		if code != ExitWaitNothingActive || out != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
}

func TestWaitWithoutRunFollowsTheOnlyUnfinishedRun(t *testing.T) {
	f, app := newWaitFake(t, waitShow("awaiting-approval"))
	f.runs = map[string][]string{"p": {"r0:committed", "r1:implement", "r2:stopped"}}
	code, out, errs := runWait(t, app, "--until", untilList)
	if code != ExitOK || out != "r1 awaiting-approval\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitWithoutRunNeedsOneProject(t *testing.T) {
	t.Run("two projects", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("implement"))
		f.projects = []string{"alpha", "beta"}
		code, out, errs := runWait(t, app)
		if code != ExitUsage || out != "" || !strings.Contains(errs, "--project") {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("--project picks one", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("awaiting-approval"))
		f.projects = []string{"alpha", "beta"}
		f.runs = map[string][]string{"alpha": {"a1:committed"}, "beta": {"b1:review"}}
		code, out, errs := runWait(t, app, "--project", "beta", "--until", untilList)
		if code != ExitOK || out != "r1 awaiting-approval\n" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
}

func TestWaitTakesRunAndFlags(t *testing.T) {
	for _, args := range [][]string{{"r1", "r1"}, {"r1", "--timeout", "-1s"}, {"r1", "--timeout", "soon"}, {"--bogus"}} {
		code, out, errs := runWait(t, waitNoDaemon(t), args...)
		if code != ExitUsage || out != "" || errs == "" {
			t.Errorf("%q: code %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
}

// multiFake is a daemon double that answers run.show per run, from one list of
// reads each (the last repeats), and sends a notice before every reply.
func multiFake(t *testing.T, perRun map[string][]daemon.ShowReply) (*waitFake, *App) {
	t.Helper()
	f, app := newWaitFake(t, waitShow("implement"))
	f.notify = true
	f.perRun = perRun
	return f, app
}

func runShow(id, item, state string) daemon.ShowReply {
	return daemon.ShowReply{ID: id, Item: item, State: state}
}

func runLanded(id, item string) daemon.ShowReply {
	r := runShow(id, item, "committed")
	r.Landed = true
	return r
}

func runApproval(id, item string) daemon.ShowReply {
	r := runShow(id, item, "awaiting-approval")
	r.Next = "ork approve " + id
	return r
}

func runQuestion(id, item, key string) daemon.ShowReply {
	r := runShow(id, item, "paused")
	r.Next = "ork answer " + id + " TEXT"
	r.Pending = &daemon.ShowPending{Kind: "question", State: "review", Role: "reviewer", Round: 1, Key: key}
	return r
}

func runErrorPause(id, item string) daemon.ShowReply {
	r := runShow(id, item, "paused")
	r.Next = "ork retry " + id
	r.Pending = &daemon.ShowPending{Kind: runrec.PendingError, State: "review", Role: "reviewer", Round: 1}
	return r
}

func TestWaitSeveralRunsPrintsEachChangedRun(t *testing.T) {
	_, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "implement"), runLanded("r1", "S1")},
		"r2": {runShow("r2", "S2", "implement"), runApproval("r2", "S2")},
	})
	code, out, errs := runWait(t, app, "r1", "r2", "--until", "landed,awaiting-approval")
	if code != ExitOK || out != "r1 S1 landed\nr2 S2 awaiting-approval next: ork approve r2\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitSlotWaitingQuestionIsNotAStop(t *testing.T) {
	for _, until := range []string{"question,stopped,landed", "paused,stopped,landed"} {
		t.Run(until, func(t *testing.T) {
			f, app := multiFake(t, map[string][]daemon.ShowReply{
				"r1": {runQuestion("r1", "S1", "old.question"), runShow("r1", "S1", "implement"), runLanded("r1", "S1")},
			})
			f.slotWait = map[string]bool{"r1": true}
			code, out, errs := runWait(t, app, "r1", "--until", until)
			if code != ExitOK || out != "r1 landed\n" {
				t.Errorf("code %d, stdout %q, stderr %q", code, out, errs)
			}
			if n := f.readsOf("r1"); n < 3 {
				t.Errorf("run.show was read %d times, want at least 3", n)
			}
		})
	}
}

func TestWaitProjectSkipsASlotWaitingQuestion(t *testing.T) {
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runQuestion("r1", "S1", "old.question")},
		"r2": {runShow("r2", "S2", "implement"), runLanded("r2", "S2")},
	})
	f.runs = map[string][]string{"p": {"r1:paused", "r2:implement"}}
	f.slotWait = map[string]bool{"r1": true}
	code, out, errs := runWait(t, app, "--project", "p", "--until", "question,landed")
	if code != ExitOK || out != "r2 S2 landed\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitQuestionStillStopsWhenTheRunDoesNotWaitForASlot(t *testing.T) {
	_, app := newWaitFake(t, runQuestion("r1", "S1", "old.question"))
	code, out, errs := runWait(t, app, "r1", "--until", "question,stopped,landed")
	want := "r1 paused\nquestion pause, reviewer round 1\ndecision key: old.question\nnext: ork answer r1 TEXT\n"
	if code != ExitWaitQuestion || out != want {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitSlotWaitingRunStopsOnANewQuestion(t *testing.T) {
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runQuestion("r1", "S1", "old.question"), runQuestion("r1", "S1", "new.question")},
	})
	f.slotWait = map[string]bool{"r1": true}
	f.afterRun = func(n int) {
		if n >= 2 {
			f.mu.Lock()
			delete(f.slotWait, "r1")
			f.mu.Unlock()
		}
	}
	code, out, errs := runWait(t, app, "r1", "--until", "question,stopped,landed")
	want := "r1 paused\nquestion pause, reviewer round 1\ndecision key: new.question\nnext: ork answer r1 TEXT\n"
	if code != ExitWaitQuestion || out != want {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitSlotWaitingJudgment(t *testing.T) {
	for _, until := range []string{"question", "paused", "stopped", "landed"} {
		t.Run(until, func(t *testing.T) {
			w := &waiter{until: []string{until}, stage: true}
			f := &followed{id: "r1", slotWait: true}
			r := runQuestion("r1", "S1", "old.question")
			if got := w.judge(f, r); got != verdictNone {
				t.Fatalf("slot-waiting question: verdict %d, want none", got)
			}
		})
	}
	t.Run("question without slot wait", func(t *testing.T) {
		w := &waiter{until: []string{"landed"}}
		f := &followed{id: "r1"}
		if got := w.judge(f, runQuestion("r1", "S1", "new.question")); got != verdictQuestion {
			t.Fatalf("new question: verdict %d, want question", got)
		}
	})
}

func TestWaitResumeWaitingPauseIsNotUntilPaused(t *testing.T) {
	run := func(t *testing.T) (*waitFake, int, string, string) {
		t.Helper()
		f, app := multiFake(t, map[string][]daemon.ShowReply{
			"r1": {runErrorPause("r1", "S1"), runLanded("r1", "S1")},
		})
		f.slotWait = map[string]bool{"r1": true}
		// landed is listed so the later show can end the wait. The error pause must not.
		code, out, errs := runWait(t, app, "r1", "--until", "paused,landed")
		return f, code, out, errs
	}
	t.Run("output", func(t *testing.T) {
		_, code, out, errs := run(t)
		if code != ExitOK || out != "r1 landed\n" || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("reads", func(t *testing.T) {
		f, _, _, _ := run(t)
		if n := f.readsOf("r1"); n < 2 {
			t.Fatalf("run.show was read %d times, want at least 2", n)
		}
	})
}

func TestWaitDaemonWaitIsNotUntilPaused(t *testing.T) {
	for _, reason := range []string{engine.HoldReason, engine.LandBuildReason} {
		t.Run(reason, func(t *testing.T) {
			run := func(t *testing.T) (*waitFake, int, string, string) {
				t.Helper()
				f, app := multiFake(t, map[string][]daemon.ShowReply{
					"r1": {runErrorPause("r1", "S1"), runLanded("r1", "S1")},
				})
				f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Wait: reason}}}
				code, out, errs := runWait(t, app, "r1", "--until", "paused,landed")
				return f, code, out, errs
			}
			t.Run("output", func(t *testing.T) {
				_, code, out, errs := run(t)
				if code != ExitOK || out != "r1 landed\n" || errs != "" {
					t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
				}
			})
			t.Run("reads", func(t *testing.T) {
				f, _, _, _ := run(t)
				if n := f.readsOf("r1"); n < 2 {
					t.Fatalf("run.show was read %d times, want at least 2", n)
				}
			})
		})
	}
}

// Covers Implement step 2: a Wait text other than the two daemon reasons still matches paused.
func TestWaitOtherWaitTextStillMatchesPaused(t *testing.T) {
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runErrorPause("r1", "S1")},
	})
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Wait: "waiting for a vendor"}}}
	code, out, errs := runWait(t, app, "r1", "--until", "paused")
	want := "r1 paused\nerror pause, reviewer round 1\nnext: ork retry r1\n"
	if code != ExitOK || out != want || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitUntilPausedPrintsOnlyTheOwnerPause(t *testing.T) {
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runErrorPause("r1", "S1")},
		"r2": {runErrorPause("r2", "S2")},
	})
	f.slotWait = map[string]bool{"r1": true}
	code, out, errs := runWait(t, app, "r1", "r2", "--until", "paused")
	want := "r2 S2 paused next: ork retry r2\n"
	if code != ExitOK || out != want || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitInProgressPauseJudgment(t *testing.T) {
	errPause := runErrorPause("r1", "S1")
	t.Run("slot wait", func(t *testing.T) {
		w := &waiter{until: []string{"paused"}}
		f := &followed{id: "r1", slotWait: true}
		if got := w.judge(f, errPause); got != verdictNone {
			t.Fatalf("verdict %d, want none", got)
		}
	})
	t.Run("daemon wait", func(t *testing.T) {
		w := &waiter{until: []string{"paused"}}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, errPause); got != verdictNone {
			t.Fatalf("verdict %d, want none", got)
		}
	})
	t.Run("daemon state change", func(t *testing.T) {
		w := &waiter{}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runShow("r1", "S1", "implement")); got != verdictNone {
			t.Fatalf("first verdict %d, want none", got)
		}
		if got := w.judge(f, runShow("r1", "S1", "land")); got != verdictNone {
			t.Fatalf("land verdict %d, want none", got)
		}
	})
	t.Run("state change without hint", func(t *testing.T) {
		w := &waiter{}
		f := &followed{id: "r1"}
		if got := w.judge(f, runShow("r1", "S1", "implement")); got != verdictNone {
			t.Fatalf("first verdict %d, want none", got)
		}
		if got := w.judge(f, runShow("r1", "S1", "land")); got != verdictChanged {
			t.Fatalf("land verdict %d, want changed", got)
		}
	})
	t.Run("owner pause", func(t *testing.T) {
		w := &waiter{until: []string{"paused"}}
		f := &followed{id: "r1"}
		if got := w.judge(f, errPause); got != verdictChanged {
			t.Fatalf("verdict %d, want changed", got)
		}
	})
	t.Run("daemon stage", func(t *testing.T) {
		w := &waiter{stage: true}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, stageReply(false, "")); got != verdictNone {
			t.Fatalf("open round verdict %d, want none", got)
		}
		ended := stageReply(true, "clean")
		ended.State = "land"
		if got := w.judge(f, ended); got != verdictStage {
			t.Fatalf("ended round verdict %d, want stage", got)
		}
	})
	t.Run("landed with hint", func(t *testing.T) {
		w := &waiter{until: []string{"landed"}}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runLanded("r1", "S1")); got != verdictChanged {
			t.Fatalf("verdict %d, want changed", got)
		}
	})
	// Covers Implement step 3: a question during a daemon wait is not a stop.
	t.Run("daemon question", func(t *testing.T) {
		w := &waiter{until: []string{"paused"}}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runQuestion("r1", "S1", "area.topic")); got != verdictNone {
			t.Fatalf("verdict %d, want none", got)
		}
	})
	// Covers Implement step 3: awaiting-approval stays a stop during a daemon wait.
	t.Run("awaiting approval", func(t *testing.T) {
		w := &waiter{until: []string{"awaiting-approval"}}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runApproval("r1", "S1")); got != verdictChanged {
			t.Fatalf("verdict %d, want changed", got)
		}
	})
	// Covers Implement step 3: a final show is unchanged while a daemon hint is set.
	t.Run("final show", func(t *testing.T) {
		w := &waiter{until: []string{"paused"}}
		f := &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runShow("r1", "S1", "stopped")); got != verdictFinal {
			t.Fatalf("verdict %d, want final", got)
		}
		// A final show named in --until still matches while the hint is set.
		w = &waiter{until: []string{"stopped"}}
		f = &followed{id: "r1", daemonWait: true}
		if got := w.judge(f, runShow("r1", "S1", "stopped")); got != verdictChanged {
			t.Fatalf("stopped in --until: verdict %d, want changed", got)
		}
	})
}

// Covers Implement step 2: one status call per round, and a failed call drops the read.
func TestWaitStatusFailureDropsTheRead(t *testing.T) {
	f, app := newWaitFake(t, waitShow("awaiting-approval"))
	f.statusErr = "status broke"
	code, out, errs := runWait(t, app, "r1", "--until", "awaiting-approval")
	if code != ExitFailure || out != "" || errs != "ork: status broke\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitSeveralRunsQuestionWins(t *testing.T) {
	_, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "implement"), runLanded("r1", "S1")},
		"r2": {runShow("r2", "S2", "implement"), runQuestion("r2", "S2", "cache.store")},
	})
	code, out, errs := runWait(t, app, "r1", "r2", "--until", "landed")
	if code != ExitWaitQuestion || out != "r1 S1 landed\nr2 S2 question key: cache.store next: ork answer r2 TEXT\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
}

func TestWaitSeveralRunsWaitsForTheFirstChange(t *testing.T) {
	const stoppedNext = "ork retry r2 --from review"
	stopped := runShow("r2", "S2", "stopped")
	stopped.Next = stoppedNext
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runShow("r1", "S1", "implement")},
		"r2": {runShow("r2", "S2", "implement"), runShow("r2", "S2", "implement"), stopped},
	})
	code, out, errs := runWait(t, app, "r1", "r2")
	if code != ExitOK || out != "r2 S2 stopped next: "+stoppedNext+"\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.readsOf("r2"); n != 3 {
		t.Errorf("r2 was read %d times, want 3: the first two reads are no change", n)
	}
	if n := f.readsOf("r1"); n != 3 {
		t.Errorf("r1 was read %d times, want 3: every read is of both runs", n)
	}
}

func TestWaitSeveralRunsSkipsAFinishedRun(t *testing.T) {
	t.Run("one run is final and the other goes on", func(t *testing.T) {
		_, app := multiFake(t, map[string][]daemon.ShowReply{
			"r1": {runShow("r1", "S1", "stopped")},
			"r2": {runShow("r2", "S2", "implement"), runLanded("r2", "S2")},
		})
		code, out, errs := runWait(t, app, "r1", "r2", "--until", "landed")
		if code != ExitOK || out != "r2 S2 landed\n" || errs != "r1 is stopped, so nothing is active; still waiting on r2\n" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("every run is final", func(t *testing.T) {
		f, app := multiFake(t, map[string][]daemon.ShowReply{
			"r1": {runShow("r1", "S1", "stopped")},
			"r2": {runLanded("r2", "S2")},
		})
		code, out, errs := runWait(t, app, "r1", "r2", "--until", "awaiting-approval")
		if code != ExitWaitNothingActive || out != "" || errs != "ork: nothing is active: r1 stopped, r2 landed\n" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
		if n := f.calls(); n != 2 {
			t.Errorf("run.show was read %d times, want 2", n)
		}
	})
	t.Run("a run the daemon does not know", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("implement"))
		f.notFound = true
		code, out, errs := runWait(t, app, "r8", "r9")
		if code != ExitWaitNothingActive || out != "" || errs != "ork: nothing is active: r8 unknown, r9 unknown\n" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
}

func TestWaitProjectFollowsEveryUnfinishedRun(t *testing.T) {
	f, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runApproval("r1", "S1")},
		"r2": {runApproval("r2", "S2")},
		"r3": {runLanded("r3", "S3")},
	})
	f.runs = map[string][]string{"p": {"r1:implement", "r2:review", "r3:committed"}}
	code, out, errs := runWait(t, app, "--project", "p", "--until", untilList)
	if code != ExitOK || out != "r1 S1 awaiting-approval next: ork approve r1\nr2 S2 awaiting-approval next: ork approve r2\n" || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.readsOf("r3"); n != 0 {
		t.Errorf("the committed run r3 was read %d times, want 0", n)
	}
}

func TestWaitSeveralRunsJSONIsAnArray(t *testing.T) {
	_, app := multiFake(t, map[string][]daemon.ShowReply{
		"r1": {runLanded("r1", "S1")},
		"r2": {runApproval("r2", "S2")},
	})
	code, out, errs := runWait(t, app, "r1", "r2", "--until", "landed,awaiting-approval", "--json")
	var got []map[string]any
	mustJSON(t, out, &got)
	if code != ExitOK || errs != "" || len(got) != 2 {
		t.Fatalf("code %d, stderr %q, stdout %s", code, errs, out)
	}
	if got[0]["run"] != "r1" || got[0]["state"] != "landed" || got[1]["run"] != "r2" || got[1]["state"] != "awaiting-approval" || got[1]["next"] != "ork approve r2" {
		t.Fatalf("elements %v", got)
	}
}

func stageReply(ended bool, exit string) daemon.ShowReply {
	r := runShow("r1", "S1", "implement")
	role := daemon.ShowRole{Role: "implementer", Round: 1, Attempt: 1}
	if ended {
		role.EndedAt = time.Now()
		role.Exit = exit
	}
	r.Roles = []daemon.ShowRole{role}
	return r
}

func TestWaitStageEndsWhenARoleRoundEnds(t *testing.T) {
	perRun := map[string][]daemon.ShowReply{"r1": {stageReply(false, ""), stageReply(true, "clean")}}
	t.Run("text", func(t *testing.T) {
		_, app := multiFake(t, perRun)
		code, out, errs := runWait(t, app, "r1", "--stage")
		if code != ExitWaitStage || out != "r1 S1 stage implementer round 1 ended clean\n" || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("json", func(t *testing.T) {
		_, app := multiFake(t, perRun)
		code, out, errs := runWait(t, app, "r1", "--stage", "--json")
		var got waitJSON
		mustJSON(t, out, &got)
		if code != ExitWaitStage || errs != "" || got.Run != "r1" || got.Item != "S1" || got.State != "stage" || got.Reason != "implementer round 1 ended clean" {
			t.Fatalf("code %d, stderr %q, stdout %s", code, errs, out)
		}
	})
	t.Run("without --stage the end is no stop", func(t *testing.T) {
		_, app := multiFake(t, perRun)
		code, out, _ := runWait(t, app, "r1", "--timeout", "100ms")
		if code != ExitWaitTimeout || out != "" {
			t.Fatalf("code %d, stdout %q", code, out)
		}
	})
	t.Run("a round that ended before the first read is no stage end", func(t *testing.T) {
		_, app := multiFake(t, map[string][]daemon.ShowReply{"r1": {stageReply(true, "clean")}})
		code, out, _ := runWait(t, app, "r1", "--stage", "--timeout", "100ms")
		if code != ExitWaitTimeout || out != "" {
			t.Fatalf("code %d, stdout %q", code, out)
		}
	})
	t.Run("a state change wins over a stage end", func(t *testing.T) {
		_, app := multiFake(t, map[string][]daemon.ShowReply{"r1": {stageReply(false, ""), func() daemon.ShowReply {
			r := stageReply(true, "clean")
			r.State = "review"
			return r
		}()}})
		code, out, errs := runWait(t, app, "r1", "--stage")
		if code != ExitOK || out != "r1 review\n" || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("several runs: a stage end beside a state change exits 0", func(t *testing.T) {
		_, app := multiFake(t, map[string][]daemon.ShowReply{
			"r1": {stageReply(false, ""), stageReply(true, "clean")},
			"r2": {runShow("r2", "S2", "implement"), runApproval("r2", "S2")},
		})
		code, out, errs := runWait(t, app, "r1", "r2", "--stage")
		if code != ExitOK || out != "r1 S1 stage implementer round 1 ended clean\nr2 S2 awaiting-approval next: ork approve r2\n" || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
}

func TestWaitSingleRunOutputIsUnchanged(t *testing.T) {
	t.Run("a question", func(t *testing.T) {
		_, app := newWaitFake(t, waitPause("question", "area.topic"))
		code, out, errs := runWait(t, app, "r1")
		want := "r1 paused\nquestion pause, reviewer round 1\ndecision key: area.topic\nnext: ork retry r1\n"
		if code != ExitWaitQuestion || out != want || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("nothing active", func(t *testing.T) {
		_, app := newWaitFake(t, waitShow("committed"))
		code, out, errs := runWait(t, app, "r1")
		if code != ExitWaitNothingActive || out != "" || errs != "ork: run r1 is committed, so nothing is active\n" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
	t.Run("the only run of a project", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("awaiting-approval"))
		f.runs = map[string][]string{"p": {"r1:implement", "r2:committed"}}
		code, out, errs := runWait(t, app, "--until", untilList)
		if code != ExitOK || out != "r1 awaiting-approval\n" || errs != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
		}
	})
}

// A notice that names a followed run makes the wait read it, and a notice that
// names only another run does not (S403, *proposed*; adj 451, cli.wait-signal).
// WaitPoll is an hour, so only a notice can wake the wait.
func TestWaitReadsOnARunNotice(t *testing.T) {
	f, app := newWaitFake(t, waitShow("implement"), waitShow("awaiting-approval"))
	type result struct {
		code        int
		out, errout string
	}
	done := make(chan result, 1)
	go func() {
		code, out, errs := runWait(t, app, "r1", "--until", untilList)
		done <- result{code, out, errs}
	}()
	notify := func(runs ...string) {
		t.Helper()
		f.mu.Lock()
		conn := f.conn
		f.mu.Unlock()
		if err := conn.Notify(daemon.MethodSnapshotChanged, daemon.SnapshotChanged{Project: "p", Parts: []string{"runs"}, Runs: runs}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for f.calls() < 1 {
		if time.Now().After(deadline) {
			t.Fatal("the wait never read r1")
		}
		time.Sleep(5 * time.Millisecond)
	}
	notify("r9")
	select {
	case r := <-done:
		t.Fatalf("a notice for another run ended the wait: %+v", r)
	case <-time.After(200 * time.Millisecond):
	}
	if n := f.calls(); n != 1 {
		t.Fatalf("run.show was read %d times after a notice for another run, want 1", n)
	}
	notify("r1")
	select {
	case r := <-done:
		if r.code != ExitOK || r.out != "r1 awaiting-approval\n" || r.errout != "" {
			t.Fatalf("code %d, stdout %q, stderr %q", r.code, r.out, r.errout)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a notice naming r1 did not end the wait")
	}
}

func TestExitCodesAreDistinct(t *testing.T) {
	// Owner decisions (cli.wait-exit-codes, adj 201, extended by adj 450): 0
	// changed to an until state, 3 question pending, 4 nothing active, 5
	// timeout, 6 only a stage end.
	codes := map[string]int{"changed": ExitWaitChanged, "question": ExitWaitQuestion, "nothing active": ExitWaitNothingActive, "timeout": ExitWaitTimeout, "stage": ExitWaitStage}
	want := map[string]int{"changed": 0, "question": 3, "nothing active": 4, "timeout": 5, "stage": 6}
	seen := map[int]string{}
	for name, code := range codes {
		if code != want[name] {
			t.Errorf("%s exits %d, want %d", name, code, want[name])
		}
		if other, dup := seen[code]; dup {
			t.Errorf("%s and %s both exit %d", name, other, code)
		}
		seen[code] = name
		if name != "changed" && (code == ExitOK || code == ExitFailure || code == ExitUsage) {
			t.Errorf("%s exits %d, which another result already uses", name, code)
		}
	}
}

func wakeOff() waitWakeResult {
	off := waitWakeStep{State: "off"}
	return waitWakeResult{Push: off, Tracking: off}
}

func TestWaitWakePrintsTheTickBeforeAndAfterTheWait(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	tick := "wake p\npush: off\ntracking: off\nfile: off\n  r1 S1 implement\n"
	want := tick + "\nr1 paused\n\n" + tick
	if code != 0 || out != want || errs != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.wakeCalls(); n != 2 {
		t.Fatalf("project.wake called %d times, want 2", n)
	}
	if f.sawGit() {
		t.Fatal("a git method ran")
	}
}

// Covers Implement step 6, first sentence: without --wake, ork wait does not
// call project.wake and prints no tick.
func TestWaitWithoutWakeDoesNotCallProjectWake(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "r1", "--project", "p", "--until", "paused")
	if code != 0 || errs != "" || out != "r1 paused\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.wakeCalls(); n != 0 {
		t.Fatalf("project.wake called %d times", n)
	}
}

func TestWaitWakeUsesTheOnlyRegisteredProject(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "--wake", "--until", "paused")
	if code != 0 || errs != "" || !strings.Contains(out, "wake p\n") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.wakeCalls(); n != 2 {
		t.Fatalf("project.wake called %d times, want 2", n)
	}
}

func TestWaitWakeNeedsAProjectWhenSeveralAreRegistered(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.projects = []string{"p", "q"}
	code, out, errs := runWait(t, app, "r1", "--wake")
	if code != 2 || out != "" || !strings.Contains(errs, "wait needs RUN or --project: 2 projects are registered (p, q)") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.wakeCalls(); n != 0 {
		t.Fatalf("project.wake called %d times", n)
	}
}

func TestWaitWakeSkipsTheWaitWhenTheFirstTickFails(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	f.wakes = []waitWakeResult{{
		Push:     waitWakeStep{State: "error", Error: "git push: no remote"},
		Tracking: waitWakeStep{State: "off"},
	}}
	code, out, _ := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 1 || out != "wake p\npush: no remote\ntracking: off\nfile: off\n  r1 S1 implement\n" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
	if n := f.calls(); n != 0 {
		t.Fatalf("run.show was called %d times", n)
	}
}

// Covers S820 Implement step 3 without requiring a socket.
func TestPushTextDropsTheRepeatedPrefix(t *testing.T) {
	for _, tc := range []struct{ message, want string }{
		{"git push: exit 128: fatal: no remote", "push: exit 128: fatal: no remote"},
		{"no remote", "push: no remote"},
	} {
		if got := pushText(daemon.WakeStep{State: "error", Error: tc.message}); got != tc.want {
			t.Errorf("pushText(%q) = %q, want %q", tc.message, got, tc.want)
		}
	}
}

func TestWaitWakePushErrorDropsTheRepeatedPrefix(t *testing.T) {
	for _, tc := range []struct {
		name, message, want string
		json                bool
	}{
		{name: "prefixed", message: "git push: exit 128: fatal: no remote", want: "push: exit 128: fatal: no remote"},
		{name: "unprefixed", message: "no remote", want: "push: no remote"},
		{name: "json", message: "git push: exit 128: fatal: no remote", want: "git push: exit 128: fatal: no remote", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, app := newWaitFake(t, waitShow("paused"))
			f.wakes = []waitWakeResult{{Push: waitWakeStep{State: "error", Error: tc.message}, Tracking: waitWakeStep{State: "off"}}}
			args := []string{"--project", "p", "--wake", "--until", "paused"}
			if tc.json {
				args = append(args, "--json")
			}
			code, out, errs := runWait(t, app, args...)
			if code != 1 || errs != "" {
				t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
			}
			if tc.json {
				var got struct {
					Before struct {
						Push waitWakeStep `json:"push"`
					} `json:"before"`
				}
				if err := json.Unmarshal([]byte(out), &got); err != nil {
					t.Fatal(err)
				}
				if got.Before.Push.Error != tc.want {
					t.Errorf("JSON push error %q, want %q", got.Before.Push.Error, tc.want)
				}
			} else if !slices.Contains(strings.Split(out, "\n"), tc.want) {
				t.Errorf("stdout lacks line %q: %q", tc.want, out)
			}
		})
	}
}

func TestWaitWakeKeepsAQuestionWhenTheSecondTickFails(t *testing.T) {
	show := runQuestion("r1", "S1", "area.topic")
	show.Pending.Ask = &runrec.OwnerQuestion{Title: "Which library should the cache use?"}
	f, app := newWaitFake(t, show)
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "paused"}}}
	f.wakes = []waitWakeResult{
		wakeOff(),
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "error", Error: "the main checkout is on dev, not the base branch main"}},
	}
	code, out, errs := runWait(t, app, "r1", "--project", "p", "--wake")
	if code != 3 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	for _, want := range []string{"Which library should the cache use?", "tracking: the main checkout is on dev, not the base branch main"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

func TestWaitWakeJSONHasNoBlankLines(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &got); err != nil || got == nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, out)
	}
	if strings.Contains(out, "\n\n") {
		t.Fatalf("stdout contains a blank line: %q", out)
	}
}

func TestWaitWakeJSONWrapsTheWaitResult(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var got struct {
		Before struct {
			Push struct {
				State string `json:"state"`
			} `json:"push"`
			Runs []struct {
				ID string `json:"id"`
			} `json:"runs"`
		} `json:"before"`
		After struct {
			Push struct {
				State string `json:"state"`
			} `json:"push"`
		} `json:"after"`
		Result struct {
			State string `json:"state"`
		} `json:"result"`
	}
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON value:\n%s", out)
	}
	if got.Before.Push.State != "off" || got.After.Push.State != "off" || got.Result.State != "paused" {
		t.Fatalf("decoded %+v", got)
	}
	found := false
	for _, r := range got.Before.Runs {
		if r.ID == "r1" {
			found = true
		}
	}
	if !found {
		t.Fatalf("before.runs lacks r1: %+v", got.Before.Runs)
	}

	t.Run("without --wake", func(t *testing.T) {
		_, app := newWaitFake(t, waitShow("paused"))
		code, out, errs := runWait(t, app, "r1", "--json", "--until", "paused")
		if code != 0 || errs != "" {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
		dec := json.NewDecoder(strings.NewReader(out))
		var got map[string]any
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, out)
		}
		if dec.More() {
			t.Fatalf("stdout holds more than one JSON value:\n%s", out)
		}
		if got["state"] != "paused" || got["item"] != "S9" || got["before"] != nil {
			t.Fatalf("fields %v", got)
		}
	})
}

func TestWaitWakeLinesFitEightyColumns(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{
		ID: "r1", Item: "S1", State: "implement", Wait: strings.Repeat("w", 70),
		Findings: []source.EngineFinding{{N: 1, Kind: runrec.FindingLater, Title: strings.Repeat("t", 70)}},
	}}}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	if strings.Contains(out, "file it:") {
		t.Fatalf("the finding command line was printed:\n%s", out)
	}
	runCut, findingCut := false, false
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line of %d bytes: %q", len(line), line)
		}
		if strings.HasPrefix(line, "  r1 ") && strings.HasSuffix(line, "...") {
			runCut = true
		}
		if strings.HasPrefix(line, "  finding ") && strings.HasSuffix(line, "...") {
			findingCut = true
		}
	}
	if !runCut || !findingCut {
		t.Fatalf("run cut %v, finding cut %v\n%s", runCut, findingCut, out)
	}
}

// Covers Implement step 6, the text of each step state.
func TestWaitWakeTextForEachStepState(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	f.wakes = []waitWakeResult{
		{Push: waitWakeStep{State: "ok"}, Tracking: waitWakeStep{State: "committed", Hash: "abc1234", Subject: "Tracking edits on main: S1", Files: 2}},
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "nothing_to_commit"}},
	}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	want := "wake p\npush: ok\ntracking: abc1234 Tracking edits on main: S1\nfile: off\n  r1 S1 implement\n\nr1 paused\n\n" +
		"wake p\npush: off\ntracking: nothing to commit\nfile: off\n  r1 S1 implement\n"
	if code != 0 || errs != "" || out != want {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
}

// The refile line prints for a clash and a refile, and not for off (S1821).
func TestWaitWakeRefileLine(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	f.wakes = []waitWakeResult{
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "off"}, Refile: waitWakeStep{State: "clash", Warning: "ID clash with origin; run ork refile p"}},
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "off"}, Refile: waitWakeStep{State: "refused", Error: "local S9 is done; refile re-files only open or parked slices"}},
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "off"}, Refile: waitWakeStep{State: "off"}},
	}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	for _, want := range []string{
		"refile: ID clash with origin; run ork refile p\n",
		"refile: refused; run ork refile p: local S9 is done",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "refile: "); n != 2 {
		t.Errorf("%d refile lines, want 2 (the off tick prints none):\n%s", n, out)
	}
}

// The refile step is in the tick JSON only when it is not off, and only the
// error state fails the tick (S1821).
func TestWaitWakeRefileJSONAndFailure(t *testing.T) {
	off := waitWakeStep{State: "off"}
	for _, tc := range []struct {
		name   string
		refile waitWakeStep
		code   int
	}{
		{"clash", waitWakeStep{State: "clash", Warning: "main clashes with origin"}, 0},
		{"off", off, 0},
		{"refused", waitWakeStep{State: "refused", Error: "a landing is in progress"}, 0},
		{"error", waitWakeStep{State: "error", Error: "refile broke"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, app := newWaitFake(t, waitShow("paused"))
			f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
			f.wakes = []waitWakeResult{{Push: off, Tracking: off, Refile: tc.refile}}
			code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
			if code != tc.code || errs != "" {
				t.Fatalf("code %d, want %d; stderr %q, stdout %q", code, tc.code, errs, out)
			}
			if tc.code != 0 {
				return
			}
			f.wakes = []waitWakeResult{{Push: off, Tracking: off, Refile: tc.refile}}
			_, out, _ = runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
			var got struct {
				Before map[string]json.RawMessage `json:"before"`
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%s", err, out)
			}
			_, has := got.Before["refile"]
			if has != (tc.refile.State != "off") {
				t.Errorf("tick JSON has refile %v for state %s, want %v", has, tc.refile.State, tc.refile.State != "off")
			}
		})
	}
}

// Covers Implement step 6, the runs and findings of a --json tick.
func TestWaitWakeJSONCarriesRunsAndFindings(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{
		ID: "r1", Item: "S1", State: "paused", Key: "area.topic", Wait: "first line\nsecond line",
		Findings: []source.EngineFinding{{N: 4, Kind: runrec.FindingLater, Title: "File this later"}},
	}}}
	code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	var got struct {
		Before struct {
			Runs []map[string]any `json:"runs"`
			Find []map[string]any `json:"findings"`
		} `json:"before"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if len(got.Before.Runs) != 1 || got.Before.Runs[0]["id"] != "r1" || got.Before.Runs[0]["item"] != "S1" || got.Before.Runs[0]["state"] != "paused" || got.Before.Runs[0]["key"] != "area.topic" || got.Before.Runs[0]["wait"] != "first line" {
		t.Fatalf("runs %v", got.Before.Runs)
	}
	if len(got.Before.Find) != 1 || got.Before.Find[0]["run"] != "r1" || got.Before.Find[0]["n"] != float64(4) || got.Before.Find[0]["kind"] != runrec.FindingLater || got.Before.Find[0]["title"] != "File this later" {
		t.Fatalf("findings %v", got.Before.Find)
	}
}

func TestWaitWakeRejectsARunOfAnotherProject(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	code, out, errs := runWait(t, app, "r9", "--project", "p", "--wake")
	if code != 2 || out != "" || !strings.Contains(errs, "wait: r9 is not a run of p") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.wakeCalls(); n != 0 {
		t.Fatalf("project.wake called %d times", n)
	}
}

func TestWaitWakePrintsStatusOnAFailedTick(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.statusErr = "status broke"
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 1 || errs != "" || !strings.Contains(out, "status: status broke") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := f.calls(); n != 0 {
		t.Fatalf("run.show was called %d times", n)
	}
}

func TestWaitWakeAfterTickFailureBecomesOne(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
	f.wakes = []waitWakeResult{
		wakeOff(),
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "error", Error: "the main checkout is on dev, not the base branch main"}},
	}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 1 || errs != "" || !strings.Contains(out, "r1 paused\n") || !strings.Contains(out, "tracking: the main checkout is on dev, not the base branch main") {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
}

func TestWaitWakeJSONBeforeFailureOmitsTheWait(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.wakes = []waitWakeResult{{
		Push:     waitWakeStep{State: "error", Error: "git push: no remote"},
		Tracking: waitWakeStep{State: "off"},
	}}
	code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
	if code != 1 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var got map[string]any
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON value:\n%s", out)
	}
	if got["before"] == nil || got["error"] != "git push: no remote" || got["result"] != nil || got["after"] != nil {
		t.Fatalf("fields %v", got)
	}
}

func TestWaitWakeJSONAfterFailureKeepsTheResult(t *testing.T) {
	show := runQuestion("r1", "S1", "area.topic")
	show.Pending.Ask = &runrec.OwnerQuestion{Title: "Which library should the cache use?"}
	f, app := newWaitFake(t, show)
	f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "paused"}}}
	f.wakes = []waitWakeResult{
		wakeOff(),
		{Push: waitWakeStep{State: "off"}, Tracking: waitWakeStep{State: "error", Error: "the main checkout is on dev, not the base branch main"}},
	}
	code, out, errs := runWait(t, app, "r1", "--json", "--project", "p", "--wake")
	if code != 3 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	dec := json.NewDecoder(strings.NewReader(out))
	var got map[string]any
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON value:\n%s", out)
	}
	if got["before"] == nil || got["after"] == nil || got["result"] == nil {
		t.Fatalf("fields %v", got)
	}
}

// Covers Implement step 6, the after-tick rule: a project.wake call that fails
// after the wait keeps the wait's question code and otherwise exits 1, and the
// error stays on the tick (stdout), not on stderr.
func TestWaitWakeAfterWakeCallFailureKeepsTheWaitCode(t *testing.T) {
	t.Run("paused becomes 1", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakeFail = 2
		code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		want := "wake p\npush: off\ntracking: off\nfile: off\n  r1 S1 implement\n\nr1 paused\n\nwake p\nerror: project p is gone\n"
		if code != 1 || errs != "" || out != want {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
	})
	t.Run("question stays 3", func(t *testing.T) {
		show := runQuestion("r1", "S1", "area.topic")
		show.Pending.Ask = &runrec.OwnerQuestion{Title: "Which library should the cache use?"}
		f, app := newWaitFake(t, show)
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "paused"}}}
		f.wakeFail = 2
		code, out, errs := runWait(t, app, "r1", "--project", "p", "--wake")
		if code != 3 || errs != "" || !strings.Contains(out, "Which library should the cache use?") || !strings.Contains(out, "tracking: off\nfile: off\n") || !strings.HasSuffix(out, "wake p\nerror: project p is gone\n") {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
	})
	t.Run("json prints one object", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakeFail = 2
		code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
		if code != 1 || errs != "" {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
		dec := json.NewDecoder(strings.NewReader(out))
		var got struct {
			Before map[string]any `json:"before"`
			After  struct {
				Error string `json:"error"`
			} `json:"after"`
			Result struct {
				State string `json:"state"`
			} `json:"result"`
		}
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, out)
		}
		if dec.More() {
			t.Fatalf("stdout holds more than one JSON value:\n%s", out)
		}
		if got.Before == nil || got.After.Error != "project p is gone" || got.Result.State != "paused" {
			t.Fatalf("decoded %+v\n%s", got, out)
		}
	})
}

func TestWaitWakePrintsTheFileStep(t *testing.T) {
	off := waitWakeStep{State: "off"}
	t.Run("nothing to file", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakes = []waitWakeResult{{Push: off, Tracking: off, File: waitWakeStep{State: "nothing_to_file"}}}
		code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 0 || errs != "" || !strings.Contains(out, "tracking: off\nfile: nothing to file\n  r1 S1 implement\n") {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
	})
	t.Run("filed", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakes = []waitWakeResult{{Push: off, Tracking: off, File: waitWakeStep{State: "filed", IDs: []string{"S810", "S811"}}}}
		code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 0 || errs != "" || !strings.Contains(out, "file: S810, S811\n") {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
	})
	t.Run("error fails the before tick", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakes = []waitWakeResult{{Push: off, Tracking: off, File: waitWakeStep{State: "error", Error: "run r1 finding 1: slicer add: add broke"}}}
		code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 1 || errs != "" || !strings.Contains(out, "file: run r1 finding 1: slicer add: add broke\n") || strings.Contains(out, "r1 paused\n") {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
	})
	t.Run("json", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakes = []waitWakeResult{{
			Push:     off,
			Tracking: waitWakeStep{State: "error", Error: "tracking broke"},
			File:     waitWakeStep{State: "error", Error: "file broke", IDs: []string{"S810"}},
		}}
		code, out, errs := runWait(t, app, "--json", "--project", "p", "--wake", "--until", "paused")
		if code != 1 || errs != "" {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
		var got struct {
			Before struct {
				File struct {
					State string   `json:"state"`
					IDs   []string `json:"ids"`
					Error string   `json:"error"`
				} `json:"file"`
			} `json:"before"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, out)
		}
		if got.Before.File.State != "error" || got.Before.File.Error != "file broke" || strings.Join(got.Before.File.IDs, ",") != "S810" || got.Error != "file broke" {
			t.Fatalf("decoded %+v\n%s", got, out)
		}
	})
	t.Run("long line", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.wakes = []waitWakeResult{{Push: off, Tracking: off, File: waitWakeStep{State: "error", Error: strings.Repeat("x", 90)}}}
		code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 1 || errs != "" {
			t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
		}
		cut := false
		for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if len(line) > 80 {
				t.Errorf("line of %d bytes: %q", len(line), line)
			}
			if strings.HasPrefix(line, "file:") && strings.HasSuffix(line, "...") {
				cut = true
			}
		}
		if !cut {
			t.Fatalf("the file line was not cut:\n%s", out)
		}
	})
}

// Covers Implement step 6, text of a tick: an error that runs over several
// lines (git prints a hint after a failed push) is one line of at most 80 bytes.
func TestWaitWakeErrorsPrintOnOneLine(t *testing.T) {
	multi := "exit 128: fatal: No configured push destination.\nhint: " + strings.Repeat("h", 75) + "\nhint: second"
	check := func(t *testing.T, out string, wantLines int) {
		t.Helper()
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(lines) != wantLines {
			t.Errorf("%d lines, want %d:\n%s", len(lines), wantLines, out)
		}
		for _, line := range lines {
			if len(line) > 80 {
				t.Errorf("line of %d bytes: %q", len(line), line)
			}
			if strings.HasPrefix(line, "hint:") || strings.HasPrefix(line, "second") {
				t.Errorf("error text spilled onto its own line: %q", line)
			}
		}
	}
	t.Run("push and tracking", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.detail = map[string][]waitStatusRun{"p": {{ID: "r1", Item: "S1", State: "implement"}}}
		f.wakes = []waitWakeResult{{
			Push:     waitWakeStep{State: "error", Error: "git push: " + multi},
			Tracking: waitWakeStep{State: "error", Error: "slicer render: first\nsecond line"},
		}}
		code, out, _ := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 1 || !strings.Contains(out, "tracking: slicer render: first second line\n") {
			t.Fatalf("code %d, stdout %q", code, out)
		}
		if !strings.Contains(out, "tracking: slicer render: first second line\nfile: off\n") {
			t.Fatalf("file line is not after tracking:\n%s", out)
		}
		check(t, out, 5)
	})
	t.Run("status", func(t *testing.T) {
		f, app := newWaitFake(t, waitShow("paused"))
		f.statusErr = "status broke\n" + strings.Repeat("s", 90)
		code, out, _ := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
		if code != 1 || !strings.Contains(out, "status: status broke s") || !strings.Contains(out, "tracking: off\nfile: off\n") {
			t.Fatalf("code %d, stdout %q", code, out)
		}
		check(t, out, 5)
	})
}

// Covers Implement step 6, the 80-byte cut: it never splits a multi-byte
// character, and the line stays at most 80 bytes.
func TestWaitWakeCutKeepsMultiByteCharactersWhole(t *testing.T) {
	// "  finding r1 1 later: " is 22 bytes; the dash starts at byte 76, so a cut
	// at byte 77 would keep only its first byte.
	title := strings.Repeat("a", 54) + "\u2014" + strings.Repeat("b", 20)
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {{
		ID: "r1", Item: "S1", State: "implement",
		Findings: []source.EngineFinding{{N: 1, Kind: runrec.FindingLater, Title: title}},
	}}}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	cut := false
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if !utf8.ValidString(line) {
			t.Errorf("line is not valid UTF-8: %q", line)
		}
		if len(line) > 80 {
			t.Errorf("line of %d bytes: %q", len(line), line)
		}
		if strings.HasPrefix(line, "  finding ") && strings.HasSuffix(line, "...") {
			cut = true
		}
	}
	if !cut {
		t.Fatalf("the finding line was not cut:\n%s", out)
	}
}

func TestWaitWakeOrdersNeedsBeforeRunning(t *testing.T) {
	f, app := newWaitFake(t, waitShow("paused"))
	f.detail = map[string][]waitStatusRun{"p": {
		{ID: "run", Item: "S2", State: "implement"},
		{ID: "need", Item: "S1", State: "paused", Key: "area.topic", Wait: "first line of the wait\nsecond line"},
		{ID: "done", Item: "S3", State: "committed"},
		{ID: "hide", Item: "S4", State: "paused", Dismissed: true},
		{ID: "need", Item: "S1", State: "paused", Findings: []source.EngineFinding{{N: 2, Kind: runrec.FindingLater, Title: "File this later"}}},
	}}
	code, out, errs := runWait(t, app, "--project", "p", "--wake", "--until", "paused")
	if code != 0 || errs != "" {
		t.Fatalf("code %d, stderr %q, stdout %q", code, errs, out)
	}
	need := "  need S1 paused key: area.topic (wait: first line of the wait)\n"
	running := "  run S2 implement\n"
	finding := "  finding need 2 later: File this later\n"
	if !strings.Contains(out, need) || !strings.Contains(out, running) || !strings.Contains(out, finding) {
		t.Fatalf("stdout %q", out)
	}
	if strings.Contains(out, "done") || strings.Contains(out, "hide") || strings.Contains(out, "file it:") || strings.Contains(out, "second line") {
		t.Fatalf("stdout printed a skipped line:\n%s", out)
	}
	if strings.Index(out, need) > strings.Index(out, running) {
		t.Fatalf("running came before needs:\n%s", out)
	}
}

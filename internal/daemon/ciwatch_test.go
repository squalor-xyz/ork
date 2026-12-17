// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const ciTestSHA = "0123456789abcdef0123456789abcdef01234567"

const (
	ciRunsInProgress = `[{"databaseId":11,"status":"in_progress","conclusion":"","url":"https://example.test/runs/11","workflowName":"test"}]`
	ciRunsDone       = `[{"databaseId":11,"status":"completed","conclusion":"success","url":"https://example.test/runs/11","workflowName":"test"},` +
		`{"databaseId":12,"status":"completed","conclusion":"failure","url":"https://example.test/runs/12","workflowName":"test"},` +
		`{"databaseId":13,"status":"completed","conclusion":"failure","url":"https://example.test/runs/13","workflowName":"lint"}]`
)

// ciGHFake answers gh. Each run list call takes the next of lists, and the last
// one again after that. A run view answers the log of its run id, or fails when
// fail names it.
type ciGHFake struct {
	t     *testing.T
	dir   string
	lists []string
	logs  map[string]string
	fail  map[string]bool
	polls int
}

func (f *ciGHFake) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	if dir != f.dir {
		f.t.Errorf("gh ran in %q, want %q", dir, f.dir)
	}
	switch {
	case len(args) >= 2 && args[0] == "run" && args[1] == "list":
		if !slices.Contains(args, "--commit") || !slices.Contains(args, ciTestSHA) {
			f.t.Errorf("gh run list args %v, want --commit %s", args, ciTestSHA)
		}
		i := min(f.polls, len(f.lists)-1)
		f.polls++
		return []byte(f.lists[i]), nil
	case len(args) >= 3 && args[0] == "run" && args[1] == "view":
		if !slices.Contains(args, "--log-failed") {
			f.t.Errorf("gh run view args %v, want --log-failed", args)
		}
		if f.fail[args[2]] {
			return nil, errors.New("view broke")
		}
		return []byte(f.logs[args[2]]), nil
	}
	f.t.Errorf("unexpected gh args %v", args)
	return nil, errors.New("unexpected gh call")
}

// ciSeams sets the CI watch seams of d: gh is found and answers from gh, and
// the watch polls at once. The returned buffer holds the watch's log.
func ciSeams(d *Daemon, gh *ciGHFake) *bytes.Buffer {
	log := &bytes.Buffer{}
	d.runs.ciLookPath = func(string) (string, error) { return "/fake/gh", nil }
	d.runs.ciGH = gh.run
	d.runs.ciPoll = time.Millisecond
	d.runs.ciTimeout = time.Minute
	d.runs.ciLog = log
	return log
}

func ciProject(t *testing.T, d *Daemon) registry.Project {
	t.Helper()
	p, err := d.registered("p")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ciFlag is the value after flag in args, or "".
func ciFlag(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// ciAdds lists each slicer add as "KEY|TITLE", in call order.
func ciAdds() []string {
	var got []string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 1 && c.Args[0] == "add" {
			got = append(got, ciFlag(c.Args, "--key")+"|"+c.Args[1])
		}
	}
	return got
}

// ciNotes lists each slicer note as "ID|TEXT", in call order.
func ciNotes() []string {
	var got []string
	for _, c := range lastFake.CallsTo("slicer") {
		if len(c.Args) > 2 && c.Args[0] == "note" {
			got = append(got, c.Args[1]+"|"+strings.TrimPrefix(c.Args[2], "--text="))
		}
	}
	return got
}

// ciLand launches a job for a run of project name. The job sets LandedAt, as a
// landing does, unless the run had already landed, and the test waits for the
// job and the watch start it makes. The job commits and pushes a file to origin,
// as a landing's step 4 does, before it sets LandedAt.
func ciLand(t *testing.T, d *Daemon, name string, alreadyLanded bool) {
	t.Helper()
	landed := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	rec := runrec.Record{ID: "r-land", Project: name, Item: "S1", State: runrec.StateCommitted}
	if alreadyLanded {
		rec.LandedAt = landed
	}
	run, err := d.runs.deps.Store.Create(rec)
	if err != nil {
		t.Fatal(err)
	}
	p := ciProject(t, d)
	r := &managedRun{engine: engine.Load(d.runDeps(p), p, run)}
	d.runs.mu.Lock()
	d.launchRun(r, func(context.Context) error {
		if alreadyLanded {
			return nil
		}
		// The job runs off the test goroutine, so it reports errors, not t.Fatal.
		if err := os.WriteFile(filepath.Join(p.Path, "landed.txt"), []byte("landed\n"), 0o644); err != nil {
			return err
		}
		for _, args := range [][]string{{"add", "landed.txt"}, {"commit", "-q", "-m", "landed"}, {"push", "-q"}} {
			if out, err := exec.Command("git", append([]string{"-C", p.Path}, args...)...).CombinedOutput(); err != nil {
				return fmt.Errorf("git %v: %v\n%s", args, err, out)
			}
		}
		return run.Update(func(rec *runrec.Record) { rec.LandedAt = landed })
	})
	d.runs.mu.Unlock()
	d.runs.wg.Wait()
}

func TestCIWatchFilesEachFailedRun(t *testing.T) {
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{
			{Stdout: `{"id":"S901","existing":false}`},
			{Stdout: `{"id":"S902","existing":false}`},
			{Stdout: `{"id":"S901","existing":true}`},
			{Stdout: `{"id":"S902","existing":true}`},
		}},
		clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
	)
	logs := map[string]string{"12": "test failed\nassert: 1 != 2\n", "13": "lint: unused var\n"}
	gh := &ciGHFake{t: t, dir: P, lists: []string{ciRunsInProgress, ciRunsDone}, logs: logs}
	ciSeams(d, gh)
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)

	if got, want := strings.Join(ciAdds(), ","), "ci-12|CI failed: test on 0123456,ci-13|CI failed: lint on 0123456"; got != want {
		t.Fatalf("slicer add calls %q, want %q", got, want)
	}
	notes := ciNotes()
	if len(notes) != 2 || !strings.HasPrefix(notes[0], "S901|") || !strings.HasPrefix(notes[1], "S902|") {
		t.Fatalf("notes %q, want one for each filed item", notes)
	}
	for i, want := range [][]string{{"https://example.test/runs/12", "assert: 1 != 2"}, {"https://example.test/runs/13", "lint: unused var"}} {
		for _, part := range want {
			if !strings.Contains(notes[i], part) {
				t.Errorf("note %d lacks %q: %q", i, part, notes[i])
			}
		}
	}

	// A second watch of the same commit: slicer answers existing, so no note is added.
	gh2 := &ciGHFake{t: t, dir: P, lists: []string{ciRunsDone}, logs: logs}
	d.runs.ciGH = gh2.run
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)
	if got := len(ciAdds()); got != 4 {
		t.Fatalf("slicer add calls = %d after the second watch, want 4", got)
	}
	if got := len(ciNotes()); got != 2 {
		t.Fatalf("slicer note calls = %d after the second watch, want 2", got)
	}
}

func TestCIWatchTimesOut(t *testing.T) {
	d, P := trackingDaemon(t)
	gh := &ciGHFake{t: t, dir: P, lists: []string{ciRunsInProgress}}
	log := ciSeams(d, gh)
	// Three one-millisecond polls, then the timeout.
	d.runs.ciTimeout = 3 * time.Millisecond
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)

	lines := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "CI watch") || !strings.Contains(lines[0], "0123456") || !strings.Contains(lines[0], "timed out") {
		t.Fatalf("log %q, want one timed out line", log.String())
	}
	if verbs := wakeSlicerVerbs("add"); len(verbs) != 0 {
		t.Fatalf("slicer add calls %v, want none", verbs)
	}
}

func TestCIWatchWithoutGhFilesNothing(t *testing.T) {
	d, _ := trackingDaemon(t)
	d.runs.ciLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	d.runs.ciGH = func(context.Context, string, ...string) ([]byte, error) {
		t.Error("gh ran without gh on PATH")
		return nil, nil
	}
	log := &bytes.Buffer{}
	d.runs.ciLog = log
	// Bounded, so a watch that still polls fails at once instead of for 30 minutes.
	d.runs.ciPoll, d.runs.ciTimeout = time.Millisecond, time.Millisecond
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)

	if got := log.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "gh is not on PATH") {
		t.Fatalf("log %q, want one gh is not on PATH line", got)
	}
	if verbs := wakeSlicerVerbs("add"); len(verbs) != 0 {
		t.Fatalf("slicer add calls %v, want none", verbs)
	}
}

// Covers Implement step 1: the log kept for a note is its last 200 lines and
// at most 16 KiB.
func TestCIWatchKeepsTheLogTail(t *testing.T) {
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Seq: []clitest.Reply{
			{Stdout: `{"id":"S901","existing":false}`},
			{Stdout: `{"id":"S902","existing":false}`},
		}},
		clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
	)
	var lines []string
	for i := range 300 {
		lines = append(lines, fmt.Sprintf("L%03d", i))
	}
	long := strings.Repeat("B", 20000)
	gh := &ciGHFake{t: t, dir: P, lists: []string{ciRunsDone}, logs: map[string]string{
		"12": strings.Join(lines, "\n") + "\n",
		"13": long + "\nEND\n",
	}}
	ciSeams(d, gh)
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)

	notes := ciNotes()
	if len(notes) != 2 {
		t.Fatalf("notes %q, want two", notes)
	}
	if strings.Contains(notes[0], "L099") || !strings.Contains(notes[0], "L100") || !strings.Contains(notes[0], "L299") {
		t.Errorf("200-line cap: note has the wrong lines: %q", notes[0])
	}
	if !strings.Contains(notes[1], "END") || strings.Count(notes[1], "B") > 16<<10 {
		t.Errorf("16 KiB cap: note holds %d B bytes, want at most %d and the last line", strings.Count(notes[1], "B"), 16<<10)
	}
}

// Covers Implement step 1: a gh error logs one line, and the watch goes on to
// the next failed run.
func TestCIWatchGoesOnAfterAnError(t *testing.T) {
	d, P := trackingDaemonWith(t,
		clitest.Route{Tool: "slicer", Args: []string{"add"}, Prefix: true, Stdout: `{"id":"S902","existing":false}`},
		clitest.Route{Tool: "slicer", Args: []string{"note"}, Prefix: true, Stdout: `{}`},
	)
	gh := &ciGHFake{t: t, dir: P, lists: []string{ciRunsDone}, logs: map[string]string{"13": "lint: unused var\n"}, fail: map[string]bool{"12": true}}
	log := ciSeams(d, gh)
	d.ciWatch(context.Background(), ciProject(t, d), ciTestSHA)

	if lines := strings.Split(strings.TrimSpace(log.String()), "\n"); len(lines) != 1 || !strings.Contains(lines[0], "gh run view 12") {
		t.Fatalf("log %q, want one line for run 12", log.String())
	}
	if got := strings.Join(ciAdds(), ","); got != "ci-13|CI failed: lint on 0123456" {
		t.Fatalf("slicer add calls %q, want only run 13", got)
	}
	if notes := ciNotes(); len(notes) != 1 || !strings.HasPrefix(notes[0], "S902|") {
		t.Fatalf("notes %q, want one for run 13", notes)
	}
}

// ciWakeFailingGit makes rev-parse fail and passes every other git call on.
func ciWakeFailingGit(t *testing.T, d *Daemon) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "git")
	body := "#!/bin/sh\ncase \"$3\" in\nrev-parse) echo no head >&2; exit 1 ;;\nesac\nexec git \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	setGitBin(d, script)
}

// ciLocalCommit commits one file on P's branch, the commit a wake push sends.
func ciLocalCommit(t *testing.T, P, file string) {
	t.Helper()
	trackingWrite(t, filepath.Join(P, file), "local\n")
	trackingGit(t, P, "add", file)
	trackingGit(t, P, "commit", "-q", "-m", "local "+file)
}

// Covers Implement steps 2 and 3: a watch starts for each push that moves
// origin's branch, with the pushed HEAD, and only when the push setting is on.
// A push that moves nothing, or whose commits change only .slicer/ files, starts
// none. The origin shapes: "ok" has origin at P's last commit, "pulled" has
// origin one commit ahead, so the wake pulls and pushes nothing.
func TestCIWatchStartsAfterEachPush(t *testing.T) {
	cases := []struct {
		name          string
		landing       bool   // the push is the landing's (step 4), not a wake's
		alreadyLanded bool   // the landing's job finds the run landed and sets nothing
		push          bool   // the project's push setting
		origin        string // "ok" takes the push, "pulled" is ahead, "broken" fails it
		ahead         string // the local commits the push sends: "code", "slicer" or "both"
		revParse      bool   // rev-parse fails after the push
		want          int    // watches started
		twice         bool   // a second wake follows, with no new commit
		logHas        string // the one log line the watch writes, if any
	}{
		{name: "wake pushes a commit", push: true, origin: "ok", ahead: "code", want: 1},
		{name: "second wake with no new commit", push: true, origin: "ok", ahead: "code", twice: true, want: 1},
		{name: "wake with nothing to push", push: true, origin: "ok", want: 0},
		{name: "wake pulls and pushes nothing", push: true, origin: "pulled", want: 0},
		{name: "wake pushes only slicer files", push: true, origin: "ok", ahead: "slicer", want: 0},
		{name: "wake pushes slicer and code files", push: true, origin: "ok", ahead: "both", want: 1},
		{name: "wake push fails", push: true, origin: "broken", ahead: "code", want: 0},
		{name: "wake push off", push: false, origin: "ok", ahead: "code", want: 0},
		{name: "landing pushes", landing: true, push: true, origin: "ok", want: 1},
		{name: "landing push off", landing: true, push: false, origin: "ok", want: 0},
		{name: "job on a run that already landed", landing: true, alreadyLanded: true, push: true, origin: "ok", want: 0},
		{name: "rev-parse fails", push: true, origin: "ok", ahead: "code", revParse: true, want: 0, logHas: "rev-parse"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, P := trackingDaemon(t)
			wakeSettings(t, d, fmt.Sprintf(`{"name":"p","push":%t}`, tc.push))
			var got []string
			d.runs.ciWatch = func(proj registry.Project, sha string) { got = append(got, proj.Name+" "+sha) }
			log := &bytes.Buffer{}
			d.runs.ciLog = log
			switch tc.origin {
			case "ok":
				wakeRemote(t, P)
			case "pulled":
				wakePullRepos(t, P, false)
			case "broken":
				wakeBrokenPushRemote(t, P)
			}
			switch tc.ahead {
			case "code":
				ciLocalCommit(t, P, "extra.txt")
			case "slicer":
				ciLocalCommit(t, P, ".slicer/slices/S9.json")
			case "both":
				ciLocalCommit(t, P, "extra.txt")
				ciLocalCommit(t, P, ".slicer/slices/S9.json")
			}
			if tc.revParse {
				ciWakeFailingGit(t, d)
			}
			if tc.landing {
				ciLand(t, d, "p", tc.alreadyLanded)
			} else {
				// A second wake pushes nothing new, and says Everything up-to-date.
				wakes := 1
				if tc.twice {
					wakes = 2
				}
				for range wakes {
					if _, err := wakeCall(d, `{"project":"p"}`); err != nil {
						t.Fatal(err)
					}
				}
			}

			if len(got) != tc.want {
				t.Fatalf("watches %v, want %d", got, tc.want)
			}
			if tc.want == 1 {
				if head := trackingGit(t, P, "rev-parse", "HEAD"); got[0] != "p "+head {
					t.Fatalf("watch %q, want the pushed HEAD %s", got[0], head)
				}
			}
			if tc.logHas == "" {
				if log.Len() != 0 {
					t.Fatalf("log %q, want none", log.String())
				}
			} else if lines := strings.Split(strings.TrimSpace(log.String()), "\n"); len(lines) != 1 || !strings.Contains(lines[0], tc.logHas) {
				t.Fatalf("log %q, want one line with %q", log.String(), tc.logHas)
			}
		})
	}
}

// Covers Implement step 2: a commit gets one watch per project, however often a
// push or a landing names it again.
func TestCIWatchOncePerCommit(t *testing.T) {
	d, _ := trackingDaemon(t)
	var got []string
	d.runs.ciWatch = func(_ registry.Project, sha string) { got = append(got, sha) }
	proj := ciProject(t, d)
	d.startCIWatch(proj, ciTestSHA)
	d.startCIWatch(proj, ciTestSHA)
	d.startCIWatch(proj, "fedcba9876543210fedcba9876543210fedcba98")
	if want := []string{ciTestSHA, "fedcba9876543210fedcba9876543210fedcba98"}; !slices.Equal(got, want) {
		t.Fatalf("watches %v, want %v", got, want)
	}
}

// Covers Implement step 1: a daemon close ends a running watch, so closeRuns
// does not wait out its timeout.
func TestCIWatchEndsOnClose(t *testing.T) {
	d, P := trackingDaemon(t)
	d.runs.ciWatch = nil
	gh := &ciGHFake{t: t, dir: P, lists: []string{ciRunsInProgress}}
	ciSeams(d, gh)
	// The watch must outlast the wait below, so only closeRuns can end it in time.
	d.runs.ciTimeout = 2 * testWait
	d.startCIWatch(ciProject(t, d), ciTestSHA)
	done := make(chan struct{})
	go func() {
		d.closeRuns()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("closeRuns waited for the CI watch")
	}
}

// ork:passes-on-base
// A watch that a closed run manager would start is not started: the check
// keeps a wake that races the close from adding to the wait group late.
func TestCIWatchNotStartedAfterClose(t *testing.T) {
	d, _ := trackingDaemon(t)
	d.runs.ciWatch = nil // the test daemon's default seam would record the call instead
	d.runs.mu.Lock()
	d.runs.closed = true
	d.runs.mu.Unlock()
	d.runs.ciLookPath = func(string) (string, error) {
		t.Error("a watch started after the run manager closed")
		return "", exec.ErrNotFound
	}
	d.startCIWatch(ciProject(t, d), ciTestSHA)
	d.runs.wg.Wait()
}

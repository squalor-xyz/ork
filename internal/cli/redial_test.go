// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// redialDaemon is a daemon double on a real socket that can end a connection
// before it replies, as a daemon does when it restarts after a rebuild. It
// answers daemon.info as a current daemon, and every other method from reply.
type redialDaemon struct {
	t     *testing.T
	reply func(method string) (any, *ipc.Error)

	// dropFirst ends the first connection, without a reply, at this method.
	// Empty drops nothing.
	dropFirst string
	// dropTimes is how many connections, counted from the first, end at
	// dropFirst. Zero means one.
	dropTimes int
	// dropAll ends every connection at accept.
	dropAll bool
	// goneOnDrop closes the listener, and so removes the socket, before the
	// dropped connection ends: the daemon is gone, not only the connection.
	goneOnDrop bool

	mu       sync.Mutex
	conns    int
	requests map[string][]int // per method, the connection (zero-based) of each request
}

// asked is how many requests of method the daemon read on connections from
// connection first on.
func (d *redialDaemon) asked(method string, first int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, c := range d.requests[method] {
		if c >= first {
			n++
		}
	}
	return n
}

// serve listens on socket and returns what stops the daemon.
func (d *redialDaemon) serve(socket string) (stop func()) {
	d.t.Helper()
	l, err := ipc.Listen(socket)
	if err != nil {
		d.t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	open := map[net.Conn]bool{}
	var closed atomic.Bool
	closeListener := func() {
		if closed.CompareAndSwap(false, true) {
			l.Close()
		}
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			nc, err := l.Accept()
			if err != nil {
				return
			}
			d.mu.Lock()
			n := d.conns
			d.conns++
			d.mu.Unlock()
			mu.Lock()
			open[nc] = true
			mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer nc.Close()
				d.serveConn(nc, n, closeListener)
			}()
		}
	}()
	return func() {
		closeListener()
		mu.Lock()
		for nc := range open {
			nc.Close()
		}
		mu.Unlock()
		wg.Wait()
	}
}

func (d *redialDaemon) serveConn(nc net.Conn, n int, closeListener func()) {
	drop := func() {
		if d.goneOnDrop {
			closeListener()
		}
	}
	if d.dropAll {
		drop()
		return
	}
	dec, enc := json.NewDecoder(nc), json.NewEncoder(nc)
	for {
		var req ipc.Request
		if dec.Decode(&req) != nil {
			return
		}
		d.mu.Lock()
		if d.requests == nil {
			d.requests = map[string][]int{}
		}
		d.requests[req.Method] = append(d.requests[req.Method], n)
		d.mu.Unlock()
		if n < max(d.dropTimes, 1) && d.dropFirst == req.Method {
			drop()
			return
		}
		resp := ipc.Response{ID: req.ID}
		if req.Method == daemon.MethodDaemonInfo {
			resp.Result, _ = json.Marshal(daemon.DaemonInfoResult{BuildID: "current"})
		} else if v, e := d.reply(req.Method); e != nil {
			resp.Error = e
		} else {
			resp.Result, _ = json.Marshal(v)
		}
		if enc.Encode(resp) != nil {
			return
		}
	}
}

func commitReply(method string) (any, *ipc.Error) {
	if method == daemon.MethodTrackingCommit {
		return daemon.TrackingCommitResult{Hash: "abc1234", Subject: "tracking", Files: 2}, nil
	}
	return nil, &ipc.Error{Code: daemon.CodeUnknownMethod, Message: "unexpected " + method}
}

// redialApp is an App on socket whose retry bound and poll are short.
func redialApp(socket string, bound time.Duration) *App {
	return &App{Socket: socket, BuildID: "current", StartWait: bound, PollEvery: 5 * time.Millisecond}
}

func runRedial(t *testing.T, a *App, ctx context.Context, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = a.Run(ctx, args, &out, &errb)
	return code, out.String(), errb.String()
}

func timeoutCtx(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func TestCallRetriesWhenTheConnectionEndsBeforeAReply(t *testing.T) {
	socket := waitSocket(t)
	d := &redialDaemon{t: t, reply: commitReply, dropFirst: daemon.MethodTrackingCommit}
	t.Cleanup(d.serve(socket))
	app := redialApp(socket, 3*time.Second)
	code, out, errs := runRedial(t, app, timeoutCtx(t, 10*time.Second), "tracking", "commit", "P")
	if code != ExitOK || out != "committed abc1234 tracking (2 files)\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := d.asked(daemon.MethodTrackingCommit, 1); n != 1 {
		t.Errorf("the restarted daemon saw %d tracking.commit requests, want 1", n)
	}
	if n := strings.Count(errs, "waiting for the daemon"); n != 1 {
		t.Errorf("stderr names waiting for the daemon %d times, want once: %q", n, errs)
	}
}

func TestCallRetriesWhenTheSocketIsGoneAndTheDaemonComesBack(t *testing.T) {
	socket := waitSocket(t)
	first := &redialDaemon{t: t, reply: commitReply, dropFirst: daemon.MethodTrackingCommit, goneOnDrop: true}
	second := &redialDaemon{t: t, reply: commitReply}
	var starts atomic.Int32
	var mu sync.Mutex
	var stops []func()
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, stop := range stops {
			stop()
		}
	})
	serveAfter := func(d *redialDaemon, delay time.Duration) {
		time.Sleep(delay)
		stop := d.serve(socket)
		mu.Lock()
		stops = append(stops, stop)
		mu.Unlock()
	}
	app := redialApp(socket, 3*time.Second)
	app.Start = func(context.Context) error {
		switch starts.Add(1) {
		case 1: // the first dial was refused: nothing runs yet
			serveAfter(first, 0)
		case 2: // the daemon is gone again and comes back late
			go serveAfter(second, 100*time.Millisecond)
		default:
			t.Error("the call asked for a third daemon start")
		}
		return nil
	}
	code, out, errs := runRedial(t, app, timeoutCtx(t, 10*time.Second), "tracking", "commit", "P")
	if code != ExitOK || out != "committed abc1234 tracking (2 files)\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := starts.Load(); n != 2 {
		t.Errorf("the call asked for %d daemon starts, want 2", n)
	}
	if n := second.asked(daemon.MethodTrackingCommit, 0); n != 1 {
		t.Errorf("the second daemon saw %d tracking.commit requests, want 1", n)
	}
	if n := strings.Count(errs, "waiting for the daemon"); n != 1 {
		t.Errorf("stderr names waiting for the daemon %d times, want once: %q", n, errs)
	}
}

func TestCallGivesUpAfterTheRetryBound(t *testing.T) {
	socket := waitSocket(t)
	d := &redialDaemon{t: t, reply: commitReply, dropAll: true}
	t.Cleanup(d.serve(socket))
	bound := 300 * time.Millisecond
	app := redialApp(socket, bound)
	start := time.Now()
	code, out, errs := runRedial(t, app, timeoutCtx(t, 30*time.Second), "tracking", "commit", "P")
	took := time.Since(start)
	if code != ExitFailure || out != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if took > bound+3*time.Second {
		t.Errorf("took %v, want within %v", took, bound+3*time.Second)
	}
	if took < bound {
		t.Errorf("gave up after %v, before the bound %v", took, bound)
	}
	if n := strings.Count(errs, "waiting for the daemon"); n != 1 {
		t.Errorf("stderr names waiting for the daemon %d times over many tries, want once: %q", n, errs)
	}
	// The last error is what the dropped connection gave: EOF, a reset or a
	// broken pipe, whichever the kernel reports first.
	lastErr := strings.Contains(errs, "EOF") || strings.Contains(errs, "connection reset") || strings.Contains(errs, "broken pipe")
	if errs == "ork: EOF\n" || !strings.Contains(errs, "did not answer at "+socket+" within 300ms: ") || !lastErr {
		t.Errorf("stderr %q: want an error that names the socket %s and the last error", errs, socket)
	}
}

func TestCallIsSentAgainOnlyOnce(t *testing.T) {
	// Adj 753: a call is sent again once. A daemon that reads the request and
	// drops the connection twice gets the request twice, although a third
	// connection would have answered it.
	socket := waitSocket(t)
	d := &redialDaemon{t: t, reply: commitReply, dropFirst: daemon.MethodTrackingCommit, dropTimes: 2}
	t.Cleanup(d.serve(socket))
	app := redialApp(socket, 3*time.Second)
	code, out, errs := runRedial(t, app, timeoutCtx(t, 10*time.Second), "tracking", "commit", "P")
	if code != ExitFailure || out != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := d.asked(daemon.MethodTrackingCommit, 0); n != 2 {
		t.Errorf("the daemon saw %d tracking.commit requests, want 2: the call and one resend", n)
	}
	if n := strings.Count(errs, "waiting for the daemon"); n != 1 {
		t.Errorf("stderr names waiting for the daemon %d times, want once: %q", n, errs)
	}
	if errs == "ork: EOF\n" || !strings.Contains(errs, "dropped the call again at "+socket+" after it was sent a second time: EOF") {
		t.Errorf("stderr %q: want an error that names the socket %s and the last error", errs, socket)
	}
}

func TestCallDoesNotRetryADaemonError(t *testing.T) {
	socket := waitSocket(t)
	d := &redialDaemon{t: t, reply: func(string) (any, *ipc.Error) {
		return nil, &ipc.Error{Code: daemon.CodeNotFound, Message: "no such project"}
	}}
	t.Cleanup(d.serve(socket))
	app := redialApp(socket, 3*time.Second)
	code, out, errs := runRedial(t, app, timeoutCtx(t, 10*time.Second), "tracking", "commit", "P")
	if code != ExitFailure || out != "" || !strings.Contains(errs, "no such project") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := d.asked(daemon.MethodTrackingCommit, 0); n != 1 {
		t.Errorf("the daemon saw %d requests, want 1", n)
	}
	if strings.Contains(errs, "waiting for the daemon") {
		t.Errorf("stderr %q: a daemon error is not a restart", errs)
	}
}

// cancelOnWrite is a writer that cancels a context when it sees text.
type cancelOnWrite struct {
	buf    bytes.Buffer
	text   string
	cancel context.CancelFunc
}

func (w *cancelOnWrite) Write(p []byte) (int, error) {
	n, err := w.buf.Write(p)
	if strings.Contains(w.buf.String(), w.text) {
		w.cancel()
	}
	return n, err
}

func TestCallRetryStopsWhenTheContextEnds(t *testing.T) {
	socket := waitSocket(t)
	d := &redialDaemon{t: t, reply: commitReply, dropAll: true}
	t.Cleanup(d.serve(socket))
	app := redialApp(socket, time.Minute)
	ctx, cancel := context.WithCancel(timeoutCtx(t, 30*time.Second))
	defer cancel()
	errw := &cancelOnWrite{text: "waiting for the daemon", cancel: cancel}
	var out bytes.Buffer
	start := time.Now()
	code := app.Run(ctx, []string{"tracking", "commit", "P"}, &out, errw)
	if code != ExitFailure || out.Len() != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out.String(), errw.buf.String())
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v after the context ended, want at once", took)
	}
	if !strings.Contains(errw.buf.String(), "waiting for the daemon") {
		t.Errorf("stderr %q: the call never waited, so the context did not end a wait", errw.buf.String())
	}
	if strings.Contains(errw.buf.String(), "did not answer") {
		t.Errorf("stderr %q: the wait ended by the context, not by the bound", errw.buf.String())
	}
}

func TestWithDaemonCommandsRetryAnEOF(t *testing.T) {
	socket := waitSocket(t)
	d := &redialDaemon{t: t, dropFirst: daemon.MethodDaemonInfo, reply: func(method string) (any, *ipc.Error) {
		if method == daemon.MethodRunShow {
			return daemon.ShowReply{ID: "r1", Item: "S9", State: "implement"}, nil
		}
		return nil, &ipc.Error{Code: daemon.CodeUnknownMethod, Message: "unexpected " + method}
	}}
	t.Cleanup(d.serve(socket))
	app := redialApp(socket, 3*time.Second)
	code, out, errs := runRedial(t, app, timeoutCtx(t, 10*time.Second), "show", "r1")
	if code != ExitOK || !strings.Contains(out, "r1") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errs)
	}
	if n := d.asked(daemon.MethodRunShow, 1); n != 1 {
		t.Errorf("the restarted daemon saw %d run.show requests, want 1", n)
	}
	if n := strings.Count(errs, "waiting for the daemon"); n != 1 {
		t.Errorf("stderr names waiting for the daemon %d times, want once: %q", n, errs)
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

const serveTestToken = "tok0123456789abcdef0123456789abcd"

func TestStatsServeWritesRunStoreWarningToCommandStderr(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	app := reportApp(t, "")
	app.Socket = filepath.Join(t.TempDir(), "none.sock")
	store := runrec.Store{Dir: filepath.Join(state, "ork", "runs")}
	if _, err := store.Create(runrec.Record{ID: "good", Project: "p"}); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(store.Dir, "bad")
	if err := os.MkdirAll(bad, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "run.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	stdout := &lineSignal{first: make(chan struct{})}
	stderr := &lockedBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-stdout.first:
		case <-ctx.Done():
		}
		cancel()
	}()
	defer func() { cancel(); <-done }()
	code := app.Run(ctx, []string{"dashboard", "--project", "p"}, stdout, stderr)
	if code != ExitOK {
		t.Fatalf("serve exit %d: %s", code, stderr.String())
	}
	if got := stderr.String(); !strings.Contains(got, "relay report run records:") || !strings.Contains(got, filepath.Join(bad, "run.json")) {
		t.Fatalf("command stderr missing partial run-store warning: %q", got)
	}
}

// lockedBuffer is a bytes.Buffer safe for the server's goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// fakeBuild returns fixed data whose generated_at counts the builds. With
// failAfterFirst set, every build after the first fails.
type fakeBuild struct {
	mu             sync.Mutex
	n              int
	failAfterFirst bool
}

func (f *fakeBuild) build(context.Context) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if f.failAfterFirst && f.n > 1 {
		return nil, nil, errors.New("slicer went away")
	}
	at := fmt.Sprintf("2026-12-03T00:00:%02dZ", f.n)
	return []byte(`{"generated_at":"` + at + `"}`), []byte("<p>page " + at + "</p>"), nil
}

func (f *fakeBuild) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func newTestReportServer(t *testing.T, port string, build func(context.Context) ([]byte, []byte, error), stderr *lockedBuffer) *reportServer {
	t.Helper()
	s := newReportServer(serveTestToken, port, build, stderr, "dashboard")
	s.debounce = 10 * time.Millisecond
	if err := s.rebuild(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s
}

func serveGet(s *reportServer, method, path, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+host+path, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// runServer runs the rebuild loop until the test ends.
func runServer(t *testing.T, s *reportServer, notices chan daemon.SnapshotChanged) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.run(ctx, notices, "p")
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// runServeUsage runs a command line that should be refused at once. A
// short context bounds a server that would wrongly start.
func runServeUsage(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	app := reportApp(t, "")
	app.Socket = filepath.Join(t.TempDir(), "none.sock")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var out, errb lockedBuffer
	code = app.Run(ctx, args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestStatsServeBindsLoopbackOnly(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.168.1.5:0"} {
		code, stdout, stderr := runServeUsage(t, "dashboard", "--project", "p", "--addr", addr)
		if code != ExitUsage || !strings.Contains(stderr, "dashboard: --addr must be 127.0.0.1 or localhost") {
			t.Errorf("--addr %s: exit %d, stdout %q, stderr %q", addr, code, stdout, stderr)
		}
	}
	for _, addr := range []string{"", "localhost:0"} {
		ln, err := newServeListener(addr)
		if err != nil {
			t.Fatalf("listen %q: %v", addr, err)
		}
		host, _, err := net.SplitHostPort(ln.Addr().String())
		ln.Close()
		if err != nil || host != "127.0.0.1" {
			t.Errorf("listen %q: host %q (%v), want 127.0.0.1", addr, host, err)
		}
	}
}

func TestStatsServeRefusesOtherModes(t *testing.T) {
	// ork dashboard --project p (S1103 moved these from ork stats p --serve)
	// takes none of the stats modes.
	for _, flag := range []string{"--json", "--friction", "--usage", "--report"} {
		code, out, stderr := runServeUsage(t, "dashboard", "--project", "p", flag)
		if msg := stderr + out; code != ExitUsage || !strings.Contains(msg, "dashboard: ") || !strings.Contains(msg, flag[1:]) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want a dashboard usage error naming it", flag, code, out, stderr)
		}
	}
}

func TestStatsAddrRequiresServe(t *testing.T) {
	code, _, stderr := runServeUsage(t, "dashboard", "--project", "p", "--html", "--addr", "127.0.0.1:0")
	if code != ExitUsage || !strings.Contains(stderr, "dashboard: --addr cannot be combined with --html") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestReportServerRejectsWrongToken(t *testing.T) {
	fb := &fakeBuild{}
	s := newTestReportServer(t, "8080", fb.build, &lockedBuffer{})
	for _, path := range []string{"/", "/wrong/", "/wrong/report.json", "/" + serveTestToken + "X/", "/" + serveTestToken, "/" + serveTestToken + "/other"} {
		rec := serveGet(s, "GET", path, "127.0.0.1:8080")
		if rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Errorf("GET %s: %d %q, want 404 with an empty body", path, rec.Code, rec.Body.String())
		}
	}
	rec := serveGet(s, "GET", "/"+serveTestToken+"/", "127.0.0.1:8080")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" || rec.Body.String() != "<p>page 2026-12-03T00:00:01Z</p>" {
		t.Errorf("page: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	rec = serveGet(s, "GET", "/"+serveTestToken+"/report.json", "127.0.0.1:8080")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" || rec.Body.String() != `{"generated_at":"2026-12-03T00:00:01Z"}` {
		t.Errorf("data: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

func TestReportServerChecksHost(t *testing.T) {
	s := newTestReportServer(t, "8080", (&fakeBuild{}).build, &lockedBuffer{})
	for host, want := range map[string]int{
		"evil.example:8080":           http.StatusForbidden,
		"127.0.0.1.evil.example:8080": http.StatusForbidden,
		"127.0.0.1:1":                 http.StatusForbidden,
		"127.0.0.1":                   http.StatusForbidden,
		"127.0.0.1:8080":              http.StatusOK,
		"localhost:8080":              http.StatusOK,
	} {
		if rec := serveGet(s, "GET", "/"+serveTestToken+"/", host); rec.Code != want {
			t.Errorf("Host %s: %d, want %d", host, rec.Code, want)
		}
	}
}

func TestReportServerRefusesNonGet(t *testing.T) {
	s := newTestReportServer(t, "8080", (&fakeBuild{}).build, &lockedBuffer{})
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if rec := serveGet(s, method, "/"+serveTestToken+"/", "127.0.0.1:8080"); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", method, rec.Code)
		}
	}
}

func TestReportServerSetsNoStoreAndNoFraming(t *testing.T) {
	s := newTestReportServer(t, "8080", (&fakeBuild{}).build, &lockedBuffer{})
	for _, path := range []string{"/", "report.json"} {
		rec := serveGet(s, "GET", "/"+serveTestToken+"/"+strings.TrimPrefix(path, "/"), "127.0.0.1:8080")
		if rec.Code != 200 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		for header, want := range map[string]string{"Cache-Control": "no-store", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer"} {
			if got := rec.Header().Get(header); got != want {
				t.Errorf("%s: %s %q, want %q", path, header, got, want)
			}
		}
	}
}

// startReportServer serves s on a loopback listener for the test.
func startReportServer(t *testing.T, build func(context.Context) ([]byte, []byte, error), stderr *lockedBuffer, ping time.Duration) (*reportServer, *httptest.Server) {
	t.Helper()
	ln, err := newServeListener("")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	s := newTestReportServer(t, port, build, stderr)
	if ping > 0 {
		s.ping = ping
	}
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: s}}
	srv.Start()
	t.Cleanup(srv.Close)
	return s, srv
}

// readEvents reads the stream's lines onto a channel.
func readEvents(t *testing.T, url string) (*http.Response, chan string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	lines := make(chan string, 16)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	return resp, lines
}

func nextLine(t *testing.T, lines chan string, within time.Duration) string {
	t.Helper()
	select {
	case line, ok := <-lines:
		if !ok {
			t.Fatal("stream ended")
		}
		return line
	case <-time.After(within):
		t.Fatalf("no line within %v", within)
	}
	return ""
}

func TestReportServerPushesOnRunChange(t *testing.T) {
	fb := &fakeBuild{}
	s, srv := startReportServer(t, fb.build, &lockedBuffer{}, 0)
	notices := make(chan daemon.SnapshotChanged, 8)
	runServer(t, s, notices)
	resp, lines := readEvents(t, srv.URL+"/"+serveTestToken+"/events")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	notices <- daemon.SnapshotChanged{Project: "p", Runs: []string{"r1"}}
	if line := nextLine(t, lines, 2*time.Second); line != "event: report" {
		t.Fatalf("line 1 %q", line)
	}
	if line := nextLine(t, lines, 2*time.Second); line != "data: 2026-12-03T00:00:02Z" {
		t.Fatalf("line 2 %q", line)
	}
	if n := fb.count(); n != 2 {
		t.Errorf("builds %d, want 2", n)
	}
	r, err := http.Get(srv.URL + "/" + serveTestToken + "/report.json")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var body bytes.Buffer
	body.ReadFrom(r.Body)
	if body.String() != `{"generated_at":"2026-12-03T00:00:02Z"}` {
		t.Errorf("report.json after the push: %q", body.String())
	}
}

func TestReportServerDropsClosedStreams(t *testing.T) {
	s, srv := startReportServer(t, (&fakeBuild{}).build, &lockedBuffer{}, 0)
	resp, _ := readEvents(t, srv.URL+"/"+serveTestToken+"/events")
	if n := s.clientCount(); n != 1 {
		t.Fatalf("clients %d after connect, want 1", n)
	}
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for s.clientCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("clients %d after the stream closed, want 0", s.clientCount())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestReportServerPingsIdleStreams(t *testing.T) {
	_, srv := startReportServer(t, (&fakeBuild{}).build, &lockedBuffer{}, 10*time.Millisecond)
	_, lines := readEvents(t, srv.URL+"/"+serveTestToken+"/events")
	if line := nextLine(t, lines, 2*time.Second); line != ": ping" {
		t.Fatalf("first line %q, want a ping", line)
	}
}

func TestReportServerIgnoresOtherNotices(t *testing.T) {
	fb := &fakeBuild{}
	s := newTestReportServer(t, "8080", fb.build, &lockedBuffer{})
	ch := s.subscribe()
	defer s.unsubscribe(ch)
	notices := make(chan daemon.SnapshotChanged, 8)
	runServer(t, s, notices)
	notices <- daemon.SnapshotChanged{Project: "q", Runs: []string{"r1"}}
	notices <- daemon.SnapshotChanged{Project: "q", Parts: []string{"open"}}
	notices <- daemon.SnapshotChanged{Project: "p", Parts: []string{"goals"}}
	select {
	case at := <-ch:
		t.Fatalf("event %q for a notice that changes no run of p", at)
	case <-time.After(200 * time.Millisecond):
	}
	if n := fb.count(); n != 1 {
		t.Errorf("builds %d, want 1", n)
	}
	// Control: a run change of p after them is seen, so the loop was reading.
	notices <- daemon.SnapshotChanged{Project: "p", Runs: []string{"r1"}}
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no event for a run change of p")
	}
	if n := fb.count(); n != 2 {
		t.Errorf("builds %d after the control notice, want 2", n)
	}
}

// TestReportServerRunAcceptsEveryProjectWhenEmpty: ork dashboard runs the
// rebuild loop with no project (S1101), so a run change of any project
// rebuilds, while a loop of project p still ignores the others.
func TestReportServerRunAcceptsEveryProjectWhenEmpty(t *testing.T) {
	for _, tc := range []struct {
		project string
		rebuild bool
	}{{"", true}, {"p", false}} {
		t.Run("project "+tc.project, func(t *testing.T) {
			fb := &fakeBuild{}
			s := newTestReportServer(t, "8080", fb.build, &lockedBuffer{})
			ch := s.subscribe()
			defer s.unsubscribe(ch)
			notices := make(chan daemon.SnapshotChanged, 8)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				s.run(ctx, notices, tc.project)
			}()
			defer func() { cancel(); <-done }()
			notices <- daemon.SnapshotChanged{Project: "q", Parts: []string{"goals"}}
			notices <- daemon.SnapshotChanged{Project: "q", Runs: []string{"r1"}}
			wait := 200 * time.Millisecond
			if tc.rebuild {
				wait = 2 * time.Second
			}
			select {
			case <-ch:
				if !tc.rebuild {
					t.Fatal("a loop of p rebuilt on a run change of q")
				}
			case <-time.After(wait):
				if tc.rebuild {
					t.Fatal("a loop of every project did not rebuild on a run change of q")
				}
			}
			want := 1
			if tc.rebuild {
				want = 2
			}
			if n := fb.count(); n != want {
				t.Errorf("builds %d, want %d", n, want)
			}
		})
	}
}

func TestReportServerRebuildsOnOpenAndItemsNotices(t *testing.T) {
	for _, part := range []string{"open", "items"} {
		t.Run(part, func(t *testing.T) {
			fb := &fakeBuild{}
			s := newTestReportServer(t, "8080", fb.build, &lockedBuffer{})
			ch := s.subscribe()
			defer s.unsubscribe(ch)
			notices := make(chan daemon.SnapshotChanged, 8)
			runServer(t, s, notices)
			notices <- daemon.SnapshotChanged{Project: "p", Parts: []string{"goals"}}
			select {
			case at := <-ch:
				t.Fatalf("event %q for a goals notice", at)
			case <-time.After(200 * time.Millisecond):
			}
			notices <- daemon.SnapshotChanged{Project: "p", Parts: []string{"goals", part}}
			select {
			case <-ch:
			case <-time.After(2 * time.Second):
				t.Fatalf("no event for a %s notice of p", part)
			}
			if n := fb.count(); n != 2 {
				t.Errorf("builds %d, want 2", n)
			}
		})
	}
}

func liveTestReport(context.Context) (relayreport.Report, error) {
	return relayreport.Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock), nil
}

func serveRows(t *testing.T, data []byte, kind string) []map[string]any {
	t.Helper()
	var r relayreport.Report
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for _, row := range r.Rows {
		if row["kind"] == kind {
			rows = append(rows, row)
		}
	}
	return rows
}

func TestServeBuildAddsLiveRows(t *testing.T) {
	calls := 0
	snapshot := func(context.Context) (source.Snapshot, error) {
		calls++
		return source.Snapshot{EngineRuns: []source.EngineRun{{ID: "r1", Item: "S1", State: runrec.StateImplement, CreatedAt: reportClock.Add(-time.Hour)}}}, nil
	}
	data, page, err := serveBuild(context.Background(), liveTestReport, snapshot, reportClock)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("snapshot calls %d, want 1", calls)
	}
	if !strings.Contains(string(page), "<h2>Running now</h2>") {
		t.Error("page has no Running now section")
	}
	if rows := serveRows(t, data, "active"); len(rows) != 1 || rows[0]["run"] != "r1" {
		t.Errorf("active rows %v, want r1", rows)
	}
	if rows := serveRows(t, data, "live_error"); len(rows) != 0 {
		t.Errorf("live_error rows %v without an error", rows)
	}

	failed := func(context.Context) (source.Snapshot, error) {
		return source.Snapshot{}, errors.New("no daemon answers")
	}
	data, page, err = serveBuild(context.Background(), liveTestReport, failed, reportClock)
	if err != nil {
		t.Fatalf("build failed with the snapshot: %v", err)
	}
	if !strings.Contains(string(page), "Live data incomplete: daemon: no daemon answers") {
		t.Error("page does not show the daemon error")
	}
	for _, bad := range []string{"Nothing running.", "No vendor is out.", "Nothing needs you."} {
		if strings.Contains(string(page), bad) {
			t.Errorf("page after a failed snapshot says %q", bad)
		}
	}
	if rows := serveRows(t, data, "active"); len(rows) != 0 {
		t.Errorf("active rows %v after a failed snapshot", rows)
	}
	if got, want := serveRows(t, data, "live_error"), []map[string]any{{"kind": "live_error", "key": "live_error:daemon", "part": "daemon", "error": "no daemon answers"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("live_error rows %v, want %v", got, want)
	}

	broken := func(context.Context) (relayreport.Report, error) {
		return relayreport.Report{}, errors.New("slicer went away")
	}
	if _, _, err := serveBuild(context.Background(), broken, snapshot, reportClock); err == nil || err.Error() != "slicer went away" {
		t.Errorf("report error %v, want slicer went away", err)
	}
}

// fakeSnapshotClient answers Snapshot with a fixed snapshot and counts Close.
type fakeSnapshotClient struct {
	snap   source.Snapshot
	closed int
}

func (f *fakeSnapshotClient) Snapshot(context.Context, registry.Project) source.Snapshot {
	return f.snap
}

func (f *fakeSnapshotClient) Close() error { f.closed++; return nil }

func TestServeSnapshotReportsAFailedCall(t *testing.T) {
	callErr := errors.New("daemon call timed out")
	failed := source.Snapshot{
		Items:   source.Result[[]slicercli.Item]{Err: callErr},
		Goals:   source.Result[*slicercli.Goals]{Err: callErr},
		Decided: source.Result[[]adjcli.Record]{Err: callErr},
		Open:    source.Result[[]adjcli.Record]{Err: callErr},
	}
	itemsOnly := source.Snapshot{Items: source.Result[[]slicercli.Item]{Err: errors.New("slicer went away")}, VendorsOut: []source.VendorOut{{Vendor: "grok"}}}
	for _, tc := range []struct {
		name    string
		snap    source.Snapshot
		wantErr string
	}{
		{"call failed", failed, "daemon call timed out"},
		{"one part failed", itemsOnly, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeSnapshotClient{snap: tc.snap}
			snap, err := serveSnapshot(context.Background(), func(context.Context) (snapshotClient, error) { return client, nil }, registry.Project{Name: "p"})
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error %v, want %q", err, tc.wantErr)
				}
			} else if err != nil || !reflect.DeepEqual(snap.VendorsOut, tc.snap.VendorsOut) {
				t.Fatalf("snapshot %+v, error %v; want the snapshot as read", snap, err)
			}
			if client.closed != 1 {
				t.Errorf("client closed %d times, want 1", client.closed)
			}
		})
	}
	_, err := serveSnapshot(context.Background(), func(context.Context) (snapshotClient, error) { return nil, errors.New("no daemon answers") }, registry.Project{Name: "p"})
	if err == nil || err.Error() != "no daemon answers" {
		t.Errorf("connect error %v, want no daemon answers", err)
	}
}

func TestReportServerCoalescesRebuilds(t *testing.T) {
	fb := &fakeBuild{}
	s := newTestReportServer(t, "8080", fb.build, &lockedBuffer{})
	ch := s.subscribe()
	defer s.unsubscribe(ch)
	notices := make(chan daemon.SnapshotChanged, 8)
	runServer(t, s, notices)
	for i := range 3 {
		notices <- daemon.SnapshotChanged{Project: "p", Runs: []string{fmt.Sprintf("r%d", i)}}
	}
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	time.Sleep(100 * time.Millisecond)
	if n := fb.count(); n != 2 {
		t.Errorf("builds %d, want 2 (one extra)", n)
	}
}

func TestReportServerKeepsServingWhenTheBuildFails(t *testing.T) {
	fb := &fakeBuild{failAfterFirst: true}
	stderr := &lockedBuffer{}
	s := newTestReportServer(t, "8080", fb.build, stderr)
	ch := s.subscribe()
	defer s.unsubscribe(ch)
	notices := make(chan daemon.SnapshotChanged, 8)
	runServer(t, s, notices)
	notices <- daemon.SnapshotChanged{Project: "p", Runs: []string{"r1"}}
	deadline := time.Now().Add(2 * time.Second)
	for stderr.String() == "" {
		if time.Now().After(deadline) {
			t.Fatal("no rebuild error written")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := stderr.String(); got != "dashboard: rebuild failed: slicer went away\n" {
		t.Errorf("stderr %q", got)
	}
	select {
	case at := <-ch:
		t.Errorf("event %q after a failed build", at)
	case <-time.After(50 * time.Millisecond):
	}
	rec := serveGet(s, "GET", "/"+serveTestToken+"/report.json", "127.0.0.1:8080")
	if rec.Code != 200 || rec.Body.String() != `{"generated_at":"2026-12-03T00:00:01Z"}` {
		t.Errorf("report.json after a failed build: %d %q", rec.Code, rec.Body.String())
	}
}

// fakeNotices is a daemon connection whose Next fails at once (dropped) or
// waits for the context.
type fakeNotices struct{ drop bool }

func (f *fakeNotices) Next(ctx context.Context) (daemon.SnapshotChanged, error) {
	if f.drop {
		return daemon.SnapshotChanged{}, errors.New("connection reset")
	}
	<-ctx.Done()
	return daemon.SnapshotChanged{}, ctx.Err()
}

func (f *fakeNotices) Close() error { return nil }

func TestReportServerKeepsServingWhenTheDaemonDrops(t *testing.T) {
	s := newTestReportServer(t, "8080", (&fakeBuild{}).build, &lockedBuffer{})
	stderr := &lockedBuffer{}
	var mu sync.Mutex
	var calls []time.Time
	again := make(chan struct{})
	connect := func(ctx context.Context) (noticeSource, error) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, time.Now())
		if len(calls) == 2 {
			close(again)
		}
		return &fakeNotices{drop: len(calls) == 1}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		followDaemon(ctx, connect, 10*time.Millisecond, make(chan daemon.SnapshotChanged), stderr, "dashboard")
	}()
	select {
	case <-again:
	case <-time.After(2 * time.Second):
		t.Fatal("no reconnect after the drop")
	}
	cancel()
	<-done
	mu.Lock()
	gap := calls[1].Sub(calls[0])
	mu.Unlock()
	if gap < 10*time.Millisecond {
		t.Errorf("reconnect after %v, want at least the 10ms retry interval", gap)
	}
	if got := stderr.String(); got != "dashboard: daemon connection lost; retrying\n" {
		t.Errorf("stderr %q", got)
	}
	if rec := serveGet(s, "GET", "/"+serveTestToken+"/", "127.0.0.1:8080"); rec.Code != 200 {
		t.Errorf("page after the drop: %d", rec.Code)
	}
}

func TestReportServerReportsAFailedConnectOnce(t *testing.T) {
	stderr := &lockedBuffer{}
	var mu sync.Mutex
	calls := 0
	third := make(chan struct{})
	connect := func(ctx context.Context) (noticeSource, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 3 {
			close(third)
		}
		return nil, errors.New("no daemon")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		followDaemon(ctx, connect, time.Millisecond, make(chan daemon.SnapshotChanged), stderr, "dashboard")
	}()
	select {
	case <-third:
	case <-time.After(2 * time.Second):
		t.Fatal("no retries")
	}
	cancel()
	<-done
	if got := stderr.String(); got != "dashboard: daemon connection lost; retrying\n" {
		t.Errorf("stderr %q, want one line for the whole outage", got)
	}
}

func TestServedPageListensAndDoesNotRefresh(t *testing.T) {
	build := func(context.Context) ([]byte, []byte, error) {
		return liveReport(relayreport.Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock))
	}
	s := newTestReportServer(t, "8080", build, &lockedBuffer{})
	rec := serveGet(s, "GET", "/"+serveTestToken+"/", "127.0.0.1:8080")
	page := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(page, `new EventSource("events")`) {
		t.Fatalf("page %d holds no EventSource:\n%s", rec.Code, page)
	}
	for _, bad := range []string{`http-equiv="refresh"`, "<script src", "http://", "https://"} {
		if strings.Contains(page, bad) {
			t.Errorf("served page holds %q", bad)
		}
	}
	rec = serveGet(s, "GET", "/"+serveTestToken+"/report.json", "127.0.0.1:8080")
	if !strings.Contains(rec.Body.String(), `"generated_at": "2026-12-03T12:00:00Z"`) {
		t.Errorf("data %q", rec.Body.String())
	}
	// The static page S839 writes still refreshes itself and does not listen.
	dir := t.TempDir()
	if _, err := relayreport.Write(dir, relayreport.Build("p", "", "", &slicercli.RelayReportStats{}, nil, nil, reportClock), true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "relay-report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if static := string(b); !strings.Contains(static, `http-equiv="refresh" content="30"`) || strings.Contains(static, "EventSource") {
		t.Errorf("static page changed: refresh %v, EventSource %v", strings.Contains(static, `http-equiv="refresh"`), strings.Contains(static, "EventSource"))
	}
}

// lineSignal is a writer that closes first after its first full line.
type lineSignal struct {
	lockedBuffer
	once  sync.Once
	first chan struct{}
}

func (l *lineSignal) Write(p []byte) (int, error) {
	n, err := l.lockedBuffer.Write(p)
	if strings.Contains(l.String(), "\n") {
		l.once.Do(func() { close(l.first) })
	}
	return n, err
}

func TestStatsServePrintsTheURL(t *testing.T) {
	app := reportApp(t, "")
	app.ServeToken = func() string { return serveTestToken }
	app.Socket = filepath.Join(t.TempDir(), "none.sock")
	stdout := &lineSignal{first: make(chan struct{})}
	stderr := &lockedBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	go func() {
		<-stdout.first
		cancel()
	}()
	code := app.Run(ctx, []string{"dashboard", "--project", "p"}, stdout, stderr)
	lines := strings.Split(stdout.String(), "\n")
	if code != ExitOK || len(lines) < 2 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if !regexp.MustCompile(`^serving p at http://127\.0\.0\.1:[0-9]+/tok0123456789abcdef0123456789abcd/$`).MatchString(lines[0]) {
		t.Errorf("line 1 %q", lines[0])
	}
	if lines[1] != "press Ctrl-C to stop" {
		t.Errorf("line 2 %q", lines[1])
	}
}

func TestStatsServePageShowsTheDaemonError(t *testing.T) {
	app := reportApp(t, "")
	app.Socket = filepath.Join(t.TempDir(), "none.sock")
	stdout := &lineSignal{first: make(chan struct{})}
	stderr := &lockedBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var page string
	var getErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancel()
		select {
		case <-stdout.first:
		case <-ctx.Done():
			return
		}
		line, _, _ := strings.Cut(stdout.String(), "\n")
		resp, err := http.Get(strings.TrimPrefix(line, "serving p at "))
		if err != nil {
			getErr = err
			return
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		page = b.String()
	}()
	code := app.Run(ctx, []string{"dashboard", "--project", "p"}, stdout, stderr)
	<-done
	if code != ExitOK || getErr != nil {
		t.Fatalf("exit %d, get %v, stderr %q", code, getErr, stderr.String())
	}
	if !strings.Contains(page, "Live data incomplete: daemon: ") || !strings.Contains(page, "<h2>Running now</h2>") {
		t.Errorf("served page has no live rows or daemon error:\n%s", page)
	}
}

func TestServeTokenIsRandom(t *testing.T) {
	a, b := newServeToken(), newServeToken()
	re := regexp.MustCompile(`^[0-9a-f]{32}$`)
	if !re.MatchString(a) || !re.MatchString(b) {
		t.Errorf("tokens %q %q, want 32 lowercase hex characters", a, b)
	}
	if a == b {
		t.Errorf("two tokens are equal: %q", a)
	}
}

func TestStatsServeHelp(t *testing.T) {
	code, out, _ := run(t, &App{}, "dashboard", "--help")
	if code != ExitOK {
		t.Fatalf("help exit %d", code)
	}
	for _, want := range []string{"[--addr HOST:PORT]", "serve the web dashboard live on 127.0.0.1 until Ctrl-C", "--project NAME is that project's relay report page"} {
		if !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
			t.Errorf("help missing %q", want)
		}
	}
	// ork stats --serve was removed (S1103): its help names neither flag.
	code, out, _ = run(t, &App{}, "stats", "--help")
	if code != ExitOK {
		t.Fatalf("stats help exit %d", code)
	}
	for _, flag := range []string{"--serve", "--addr"} {
		if strings.Contains(out, flag) {
			t.Errorf("stats help still names %s", flag)
		}
	}
}

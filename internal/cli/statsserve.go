// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/relayreport"
	"github.com/squalor-xyz/ork/internal/source"
)

// ork stats --serve (S859, adj 859 foreground-serve, adj 880 sse, adj 881
// random-with-addr) serves the S839 report page on a loopback port until the
// context ends. It holds one subscribed daemon connection and rebuilds the
// page when a run, the open adj records or the items of the project change;
// each rebuild adds the live rows from one daemon snapshot (S892). The daemon
// opens no TCP port, and the server writes no file. ork dashboard (S1101,
// *proposed*) serves its pages through the same server (serveReport).

const (
	serveDebounce  = 2 * time.Second  // how long notices settle before a rebuild
	servePing      = 30 * time.Second // the comment line that keeps an idle stream checked
	serveRetry     = 30 * time.Second // how often a lost daemon connection is tried again
	serveShutdown  = 5 * time.Second  // how long open requests get after Ctrl-C
	serveReadLimit = 10 * time.Second // ReadHeaderTimeout
)

// serveUsageError is an --addr the server refuses; the command reports it as
// a usage error.
type serveUsageError string

func (e serveUsageError) Error() string { return string(e) }

// newServeToken is the URL token: 16 random bytes as 32 hex characters.
func newServeToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}

// newServeListener listens on 127.0.0.1. An empty addr picks a free port;
// otherwise the host must be 127.0.0.1 or localhost, and localhost listens on
// 127.0.0.1.
func newServeListener(addr string) (net.Listener, error) {
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, serveUsageError(fmt.Sprintf("--addr %q is not HOST:PORT", addr))
	}
	if host != "127.0.0.1" && !strings.EqualFold(host, "localhost") {
		return nil, serveUsageError("--addr must be 127.0.0.1 or localhost")
	}
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
}

// reportServer serves the last good page and data under /TOKEN/ and pushes a
// report event to each open stream when a rebuild succeeds.
type reportServer struct {
	token, port string
	build       func(context.Context) (data, page []byte, err error)
	debounce    time.Duration
	ping        time.Duration
	stderr      io.Writer
	label       string // the stderr prefix: the serving command

	mu          sync.Mutex
	data, page  []byte
	generatedAt string
	clients     map[chan string]struct{}
}

func newReportServer(token, port string, build func(context.Context) ([]byte, []byte, error), stderr io.Writer, label string) *reportServer {
	return &reportServer{token: token, port: port, build: build, debounce: serveDebounce, ping: servePing, stderr: stderr, label: label, clients: map[chan string]struct{}{}}
}

// rebuild builds once. On success it keeps the new bytes and signals every
// stream; a stream whose signal is still unread keeps that one. On error the
// old bytes stay.
func (s *reportServer) rebuild(ctx context.Context) error {
	data, page, err := s.build(ctx)
	if err != nil {
		return err
	}
	var head struct {
		GeneratedAt string `json:"generated_at"`
	}
	_ = json.Unmarshal(data, &head)
	s.mu.Lock()
	s.data, s.page, s.generatedAt = data, page, head.GeneratedAt
	for ch := range s.clients {
		select {
		case ch <- head.GeneratedAt:
		default:
		}
	}
	s.mu.Unlock()
	return nil
}

// run rebuilds after notices of project that name a run, or the open adj
// records or the items (the live rows, S892), once they have settled for the
// debounce interval, until ctx ends. An empty project takes the notices of
// every project (ork dashboard, S1101).
func (s *reportServer) run(ctx context.Context, notices <-chan daemon.SnapshotChanged, project string) {
	timer := time.NewTimer(s.debounce)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-notices:
			if project != "" && n.Project != project || len(n.Runs) == 0 && !slices.Contains(n.Parts, "open") && !slices.Contains(n.Parts, "items") {
				continue
			}
			timer.Reset(s.debounce)
		case <-timer.C:
			if err := s.rebuild(ctx); err != nil && ctx.Err() == nil {
				fmt.Fprintf(s.stderr, "%s: rebuild failed: %v\n", s.label, err)
			}
		}
	}
}

func (s *reportServer) subscribe() chan string {
	ch := make(chan string, 1)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	return ch
}

func (s *reportServer) unsubscribe(ch chan string) {
	s.mu.Lock()
	delete(s.clients, ch)
	s.mu.Unlock()
}

func (s *reportServer) clientCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients)
}

// ServeHTTP checks the method, then the Host header, then the token.
func (s *reportServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet {
		h.Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || (host != "127.0.0.1" && !strings.EqualFold(host, "localhost")) || port != s.port {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	seg, rest, found := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !found || !strings.HasPrefix(r.URL.Path, "/") || subtle.ConstantTimeCompare([]byte(seg), []byte(s.token)) != 1 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch rest {
	case "":
		s.mu.Lock()
		page := s.page
		s.mu.Unlock()
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	case "report.json":
		s.mu.Lock()
		data := s.data
		s.mu.Unlock()
		h.Set("Content-Type", "application/json")
		w.Write(data)
	case "events":
		s.events(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// events is the server-sent event stream. It ends with the request.
func (s *reportServer) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	ch := s.subscribe()
	defer s.unsubscribe(ch)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	ping := time.NewTicker(s.ping)
	defer ping.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case at := <-ch:
			_, err = fmt.Fprintf(w, "event: report\ndata: %s\n\n", at)
		case <-ping.C:
			_, err = io.WriteString(w, ": ping\n\n")
		}
		if err != nil {
			return
		}
		flusher.Flush()
	}
}

// noticeSource is one subscribed daemon connection.
type noticeSource interface {
	Next(context.Context) (daemon.SnapshotChanged, error)
	Close() error
}

// followDaemon forwards the notices of one subscribed connection until ctx
// ends. When the connection cannot be made or drops, it writes one line for
// the outage, prefixed with label, and tries again every retry interval.
func followDaemon(ctx context.Context, connect func(context.Context) (noticeSource, error), retry time.Duration, notices chan<- daemon.SnapshotChanged, stderr io.Writer, label string) {
	lost := false
	for {
		src, err := connect(ctx)
		if err == nil {
			lost = false
			err = forwardNotices(ctx, src, notices)
			src.Close()
		}
		if ctx.Err() != nil {
			return
		}
		if !lost {
			fmt.Fprintf(stderr, "%s: daemon connection lost; retrying\n", label)
			lost = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

func forwardNotices(ctx context.Context, src noticeSource, notices chan<- daemon.SnapshotChanged) error {
	for {
		n, err := src.Next(ctx)
		if err != nil {
			return err
		}
		select {
		case notices <- n:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// liveReport is the data and the live page of one report.
func liveReport(r relayreport.Report) (data, page []byte, err error) {
	data, err = json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	page, err = relayreport.LivePage(r)
	if err != nil {
		return nil, nil, err
	}
	return append(data, '\n'), page, nil
}

// serveBuild builds one served page (S892, adj 882, adj 897): the report,
// then the live rows from one daemon snapshot. A failed snapshot adds one
// live_error row (part daemon) and the page still builds.
func serveBuild(ctx context.Context, report func(context.Context) (relayreport.Report, error), snapshot func(context.Context) (source.Snapshot, error), now time.Time) ([]byte, []byte, error) {
	r, err := report(ctx)
	if err != nil {
		return nil, nil, err
	}
	snap, err := snapshot(ctx)
	if err != nil {
		relayreport.AddLiveError(&r, "daemon", err)
	} else {
		relayreport.AddLive(&r, snap, now)
	}
	return liveReport(r)
}

// snapshotClient is the part of a daemon connection a rebuild uses.
type snapshotClient interface {
	Snapshot(context.Context, registry.Project) source.Snapshot
	Close() error
}

// serveSnapshot reads one snapshot of project on a new connection and closes
// it. A call that failed as a whole is an error: daemon.Client.Snapshot then
// puts the one call error in every part and lists no runs or vendors, so the
// page would otherwise say nothing runs and no vendor is out.
func serveSnapshot(ctx context.Context, connect func(context.Context) (snapshotClient, error), project registry.Project) (source.Snapshot, error) {
	c, err := connect(ctx)
	if err != nil {
		return source.Snapshot{}, err
	}
	defer c.Close()
	snap := c.Snapshot(ctx, project)
	if snap.Items.Err != nil && snap.Goals.Err != nil && snap.Decided.Err != nil {
		return source.Snapshot{}, snap.Items.Err
	}
	return snap, nil
}

// statsServe is ork stats --serve. The project is the named one, else the
// registered project at the current directory.
func (a *App) statsServe(ctx context.Context, o *output, project registry.Project, root, since, addr string) int {
	if project.Name == "" {
		path, err := registry.DefaultPath()
		if err != nil {
			return o.fail(ExitFailure, "registry", err.Error())
		}
		file, err := registry.Load(path)
		if err != nil {
			return o.fail(ExitFailure, "registry", err.Error())
		}
		for _, p := range file.Projects {
			if p.Path == root {
				project = p
				break
			}
		}
		if project.Name == "" {
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no registered project at %s; name one: ork stats PROJECT --serve", root))
		}
	}
	return a.serveReport(ctx, o, serveSpec{
		command: "stats",
		label:   "stats --serve",
		name:    project.Name,
		project: project.Name,
		addr:    addr,
		focus:   func() ([]string, error) { return []string{project.Name}, nil },
		build: func(ctx context.Context) ([]byte, []byte, error) {
			return serveBuild(ctx, func(ctx context.Context) (relayreport.Report, error) {
				return a.buildReport(ctx, project.Name, root, since, "", o.stderr)
			}, func(ctx context.Context) (source.Snapshot, error) {
				return serveSnapshot(ctx, func(ctx context.Context) (snapshotClient, error) {
					c, err := a.connect(ctx)
					if err != nil {
						return nil, err
					}
					return c, nil
				}, project)
			}, time.Now())
		},
	})
}

// serveSpec is one page that serveReport serves.
type serveSpec struct {
	command string                   // the usage error prefix: stats or dashboard
	label   string                   // the stderr prefix: stats --serve or dashboard
	name    string                   // what the first line says is served
	project string                   // the project whose notices rebuild; "" is every project
	addr    string                   // --addr; "" picks a free port
	focus   func() ([]string, error) // the projects the daemon connection subscribes to
	build   func(context.Context) (data, page []byte, err error)
}

// serveReport is the server of ork stats --serve and ork dashboard (S859,
// S1101): it listens on 127.0.0.1, builds once, prints the URL and serves the
// page until ctx ends. One subscribed daemon connection feeds the rebuilds.
func (a *App) serveReport(ctx context.Context, o *output, spec serveSpec) int {
	ln, err := newServeListener(spec.addr)
	if err != nil {
		var usage serveUsageError
		if errors.As(err, &usage) {
			return o.usage("%s: %v", spec.command, err)
		}
		return o.failErr(err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	token := newServeToken
	if a.ServeToken != nil {
		token = a.ServeToken
	}
	tok := token()
	s := newReportServer(tok, port, spec.build, o.stderr, spec.label)
	if err := s.rebuild(ctx); err != nil {
		return o.failErr(err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	srv := &http.Server{Handler: s, ReadHeaderTimeout: serveReadLimit, BaseContext: func(net.Listener) context.Context { return ctx }}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	notices := make(chan daemon.SnapshotChanged, 1)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		s.run(ctx, notices, spec.project)
	}()
	go func() {
		defer wg.Done()
		followDaemon(ctx, func(ctx context.Context) (noticeSource, error) {
			focus, err := spec.focus()
			if err != nil {
				return nil, err
			}
			c, err := a.connect(ctx)
			if err != nil {
				return nil, err
			}
			if err := c.Subscribe(ctx, focus); err != nil {
				c.Close()
				return nil, err
			}
			return c, nil
		}, serveRetry, notices, o.stderr, spec.label)
	}()
	fmt.Fprintf(o.stdout, "serving %s at http://127.0.0.1:%s/%s/\n", spec.name, port, tok)
	fmt.Fprintln(o.stdout, "press Ctrl-C to stop")

	code := ExitOK
	select {
	case <-ctx.Done():
	case err := <-served:
		code = o.failErr(err)
	}
	cancel()
	stop, stopped := context.WithTimeout(context.WithoutCancel(ctx), serveShutdown)
	defer stopped()
	srv.Shutdown(stop)
	wg.Wait()
	return code
}

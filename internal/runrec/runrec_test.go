// SPDX-License-Identifier: GPL-3.0-or-later

package runrec

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestMain(m *testing.M) {
	clitest.Main()
	os.Exit(clitest.Run(m))
}

var t0 = time.Date(2026, 10, 19, 16, 12, 0, 0, time.UTC)

// stepClock is a fake clock: every call returns the previous time plus step.
type stepClock struct {
	mu   sync.Mutex
	next time.Time
	step time.Duration
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.next
	c.next = c.next.Add(c.step)
	return t
}

func newStore(t *testing.T) *Store {
	t.Helper()
	clock := &stepClock{next: t0, step: time.Minute}
	return &Store{Dir: filepath.Join(t.TempDir(), "runs"), Now: clock.Now}
}

func rec(id string) Record {
	return Record{ID: id, Project: "ork", Item: "S04", Worktree: "/p/.worktrees/S04", Branch: "S04", State: StateSetup, Round: 1}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCreateWritesRunJSONAndOpenReadsItBack(t *testing.T) {
	s := newStore(t)
	r := rec("ork-20261019-161200-a1b2")
	r.Roles = []RoleRecord{{Role: "implementer", Round: 1, Vendor: "claude", PGID: 4242, StartedAt: t0}}
	r.Lineup = map[string][]LineupEntry{"implementer": {{Vendor: "claude", Model: "sonnet", Effort: "high"}}}
	run, err := s.Create(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, r.ID, "run.json")
	if run.Dir() != filepath.Join(s.Dir, r.ID) || s.RunDir(r.ID) != run.Dir() {
		t.Fatalf("Dir() = %q, RunDir = %q", run.Dir(), s.RunDir(r.ID))
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(readFile(t, path)), &raw); err != nil {
		t.Fatal(err)
	}
	if raw["version"] != float64(1) || raw["id"] != r.ID || raw["item"] != "S04" || raw["state"] != "setup" {
		t.Fatalf("run.json: %v", raw)
	}
	for _, key := range []string{"roles", "checks", "approvals", "questions", "writes"} {
		if _, ok := raw[key].([]any); !ok {
			t.Errorf("%s must be a list, got %v", key, raw[key])
		}
	}
	if raw["commit"] != nil {
		t.Errorf("commit must be null before a commit, got %v", raw["commit"])
	}
	if !strings.HasPrefix(readFile(t, path), "{\n  \"version\": 1,") {
		t.Errorf("run.json is not indented JSON:\n%s", readFile(t, path))
	}
	got, err := s.Open(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	snap := got.Snapshot()
	if snap.Version != Version || snap.CreatedAt != t0 || snap.UpdatedAt != t0 {
		t.Fatalf("version and times: %+v", snap)
	}
	if len(snap.Roles) != 1 || snap.Roles[0].PGID != 4242 || !snap.Roles[0].Running() {
		t.Fatalf("roles: %+v", snap.Roles)
	}
	if !reflect.DeepEqual(snap.Lineup, r.Lineup) {
		t.Fatalf("lineup: %+v", snap.Lineup)
	}
}

// A lineup entry keeps the text the matrix gave beside the model ork resolved
// (S244, *proposed*), and writes no requested key for a pinned model.
func TestLineupEntryKeepsRequestedBesideTheResolvedModel(t *testing.T) {
	s := newStore(t)
	r := rec("a")
	r.Lineup = map[string][]LineupEntry{"implementer": {
		{Vendor: "codex", Model: "gpt-6.2-sol", Effort: "high", Requested: "gpt-*-sol@latest"},
		{Vendor: "claude", Model: "sonnet", Effort: "high"},
	}}
	run, err := s.Create(r)
	if err != nil {
		t.Fatal(err)
	}
	text := readFile(t, filepath.Join(run.Dir(), "run.json"))
	if n := strings.Count(text, `"requested"`); n != 1 || !strings.Contains(text, `"requested": "gpt-*-sol@latest"`) {
		t.Errorf("run.json must hold requested once, for the resolved entry:\n%s", text)
	}
	got, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Snapshot().Lineup, r.Lineup) {
		t.Errorf("lineup after a reopen: %+v", got.Snapshot().Lineup)
	}
}

// ModelLabel is what plans and lineups print for an entry (S245, *proposed*): a
// resolved latest model says so and names what it resolved to; a pinned model
// is its own name.
func TestModelLabelShowsLatestResolution(t *testing.T) {
	for _, tc := range []struct {
		entry LineupEntry
		want  string
	}{
		{LineupEntry{Model: "gpt-6.2-sol", Requested: "gpt-*-sol@latest"}, "latest (resolves to gpt-6.2-sol)"},
		{LineupEntry{Model: "opus"}, "opus"},
		{LineupEntry{Vendor: "claude", Model: "opus", Effort: "high"}, "opus"},
	} {
		if got := ModelLabel(tc.entry); got != tc.want {
			t.Errorf("ModelLabel(%+v) = %q, want %q", tc.entry, got, tc.want)
		}
	}
}

func TestCreateRefusesAnExistingRunAndAnEmptyID(t *testing.T) {
	s := newStore(t)
	if _, err := s.Create(rec("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(rec("a")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second create: %v", err)
	}
	for _, bad := range []string{"", "../x", "a/b"} {
		if _, err := s.Create(rec(bad)); err == nil {
			t.Errorf("id %q was accepted", bad)
		}
	}
}

func TestUpdateWritesAtomicallyAndStampsUpdatedAt(t *testing.T) {
	s := newStore(t)
	run, err := s.Create(rec("a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *Record) { r.State = StateImplement; r.Round = 2 }); err != nil {
		t.Fatal(err)
	}
	snap := run.Snapshot()
	if snap.State != StateImplement || snap.Round != 2 || !snap.UpdatedAt.After(snap.CreatedAt) {
		t.Fatalf("snapshot: %+v", snap)
	}
	reopened, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot(); got.State != StateImplement || got.Round != 2 {
		t.Fatalf("reopened: %+v", got)
	}
	entries, _ := os.ReadDir(run.Dir())
	if len(entries) != 1 || entries[0].Name() != "run.json" {
		t.Fatalf("directory holds %v, want run.json only", entries)
	}
}

func TestFailedUpdateLeavesTheFileAndTheRecordAsTheyWere(t *testing.T) {
	s := newStore(t)
	run, err := s.Create(rec("a"))
	if err != nil {
		t.Fatal(err)
	}
	before := readFile(t, filepath.Join(run.Dir(), "run.json"))
	boom := errors.New("disk full")
	orig := writeTemp
	writeTemp = func(f *os.File, data []byte) error { return boom }
	defer func() { writeTemp = orig }()
	if err := run.Update(func(r *Record) { r.State = StateReview }); !errors.Is(err, boom) {
		t.Fatalf("Update: %v", err)
	}
	writeTemp = orig
	if got := readFile(t, filepath.Join(run.Dir(), "run.json")); got != before {
		t.Fatalf("run.json changed by a failed write:\n%s", got)
	}
	if got := run.Snapshot().State; got != StateSetup {
		t.Fatalf("record kept the failed change: state %q", got)
	}
	entries, _ := os.ReadDir(run.Dir())
	if len(entries) != 1 {
		t.Fatalf("a temporary file was left behind: %v", entries)
	}
}

func TestOpenRefusesWhatItDoesNotKnow(t *testing.T) {
	s := newStore(t)
	run, _ := s.Create(rec("a"))
	path := filepath.Join(run.Dir(), "run.json")
	good := readFile(t, path)
	for name, bad := range map[string]string{
		"version":  strings.Replace(good, `"version": 1`, `"version": 2`, 1),
		"key":      strings.Replace(good, `"version": 1,`, `"version": 1, "surprise": true,`, 1),
		"trailing": good + "{}",
		"json":     "{",
	} {
		if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Open("a"); err == nil {
			t.Errorf("%s: Open accepted the file", name)
		} else if name == "version" && !strings.Contains(err.Error(), "version 2") {
			t.Errorf("version error does not name the version: %v", err)
		} else if name == "key" && !strings.Contains(err.Error(), "surprise") {
			t.Errorf("unknown key error does not name the key: %v", err)
		}
	}
	if _, err := s.Open("nope"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing run: %v", err)
	}
}

func TestDeniedCommandTextNamesTheCallAndItsDetail(t *testing.T) {
	for _, tc := range []struct {
		d    DeniedCommand
		want string
	}{
		{DeniedCommand{Tool: "Bash", Command: "git push origin main"}, "Bash: git push origin main"},
		{DeniedCommand{Tool: "Write", Command: "/x.txt"}, "Write: /x.txt"},
		{DeniedCommand{Tool: "Write"}, "Write"},
	} {
		if got := tc.d.Text(); got != tc.want {
			t.Errorf("Text() of %+v is %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestDeniedCommandsRoundTripThroughRunJSON(t *testing.T) {
	s := newStore(t)
	r := rec("denied")
	r.Roles = []RoleRecord{{Role: "implementer", Round: 1, Vendor: "claude", StartedAt: t0,
		Denials:        []string{"Bash", "Write"},
		DeniedCommands: []DeniedCommand{{Tool: "Bash", Command: "git status"}, {Tool: "Write"}}}}
	run, err := s.Create(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Open("denied")
	if err != nil {
		t.Fatal(err)
	}
	if roles := got.Snapshot().Roles; len(roles) != 1 || !reflect.DeepEqual(roles[0].DeniedCommands, r.Roles[0].DeniedCommands) {
		t.Fatalf("denied commands did not round-trip: %+v", roles)
	}
	if strings.Contains(readFile(t, filepath.Join(run.Dir(), "run.json")), `"command": ""`) {
		t.Errorf("an entry with no detail must omit command")
	}
}

func TestRunRecordFromBeforeS45LoadsWithoutCommands(t *testing.T) {
	// The run.json a pre-S45 ork wrote: a role with denials and no denied_commands.
	const legacy = `{"version":1,"id":"legacy","project":"ork","item":"S04","worktree":"/p/.worktrees/S04","branch":"S04",
"contract":7,"state":"stopped","round":1,
"roles":[{"role":"implementer","round":1,"vendor":"claude","started_at":"2026-10-19T16:12:00Z","ended_at":"2026-10-19T16:20:00Z","exit":"error","denials":["Bash","Write"]}],
"checks":[],"approvals":[],"questions":[],"writes":[],"created_at":"2026-10-19T16:12:00Z","updated_at":"2026-10-19T16:20:00Z"}`
	s := newStore(t)
	if err := os.MkdirAll(s.RunDir("legacy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.RunDir("legacy"), "run.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := s.Open("legacy")
	if err != nil {
		t.Fatalf("pre-S45 record refused: %v", err)
	}
	if role := got.Snapshot().Roles[0]; !reflect.DeepEqual(role.Denials, []string{"Bash", "Write"}) || role.DeniedCommands != nil {
		t.Fatalf("pre-S45 role: %+v", role)
	}
	run, err := s.Open("legacy")
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *Record) { r.State = StateCommitted }); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, filepath.Join(s.RunDir("legacy"), "run.json")), "denied_commands") {
		t.Errorf("a record without commands must not write denied_commands")
	}
}

// S380, *proposed*: a record written before the session total fields loads with
// the usage it holds, and is written back without the new fields.
func TestOldRecordIsReadUnchanged(t *testing.T) {
	const old = `{"version":1,"id":"old","project":"ork","item":"S04","worktree":"/p/.worktrees/S04","branch":"S04",
"contract":12,"state":"stopped","round":1,
"roles":[{"role":"implementer","round":1,"vendor":"claude","session":"s1","started_at":"2026-10-19T16:12:00Z","ended_at":"2026-10-19T16:20:00Z","exit":"ok","tokens":120,"cost_usd":4.75},
{"role":"implementer","round":2,"vendor":"claude","session":"s1","started_at":"2026-10-19T16:21:00Z","ended_at":"2026-10-19T16:22:00Z","exit":"ok","tokens":30,"cost_usd":6.4}],
"checks":[],"approvals":[],"questions":[],"writes":[],"created_at":"2026-10-19T16:12:00Z","updated_at":"2026-10-19T16:22:00Z"}`
	s := newStore(t)
	if err := os.MkdirAll(s.RunDir("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.RunDir("old"), "run.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	run, err := s.Open("old")
	if err != nil {
		t.Fatalf("old record refused: %v", err)
	}
	roles := run.Snapshot().Roles
	if len(roles) != 2 || roles[0].Tokens != 120 || roles[0].CostUSD != 4.75 || roles[1].Tokens != 30 || roles[1].CostUSD != 6.4 {
		t.Fatalf("old roles changed: %+v", roles)
	}
	if roles[0].SessionTokens != 0 || roles[0].SessionCostUSD != 0 {
		t.Fatalf("old role holds session totals: %+v", roles[0])
	}
	if err := run.Update(func(r *Record) { r.State = StateCommitted }); err != nil {
		t.Fatal(err)
	}
	written := readFile(t, filepath.Join(s.RunDir("old"), "run.json"))
	if strings.Contains(written, "session_tokens") || strings.Contains(written, "session_cost_usd") {
		t.Errorf("an old record must not gain session totals:\n%s", written)
	}
	roles[0].SessionTokens, roles[0].SessionCostUSD = 250, 1.5
	b, err := json.Marshal(roles[0])
	if err != nil || !strings.Contains(string(b), `"session_tokens":250`) || !strings.Contains(string(b), `"session_cost_usd":1.5`) {
		t.Errorf("session totals do not round-trip: %s, %v", b, err)
	}
}

func TestStateDocSaysACommandIsCappedNotScrubbed(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "state.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Join(strings.Fields(string(b)), " ")
	for _, want := range []string{"denied_commands", "200 characters", "A recorded command can hold secrets", "capped, not scrubbed", "pre-S45 ork refuses"} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/state.md lacks %q", want)
		}
	}
}

func TestListIsOldestFirstAndKeepsGoodRunsBesideACorruptOne(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"c", "a", "b"} {
		if _, err := s.Create(rec(id)); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(s.Dir, "empty-dir"), 0o755) // no run.json: ignored
	runs, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range runs {
		ids = append(ids, r.Snapshot().ID)
	}
	if want := []string{"c", "a", "b"}; !reflect.DeepEqual(ids, want) { // creation order
		t.Fatalf("List = %v, want %v", ids, want)
	}
	os.WriteFile(filepath.Join(s.Dir, "a", "run.json"), []byte("{"), 0o644)
	runs, err = s.List()
	if err == nil || !strings.Contains(err.Error(), "a") || len(runs) != 2 {
		t.Fatalf("with a corrupt record: %d runs, err %v", len(runs), err)
	}
}

func TestListOfAMissingDirectoryIsEmpty(t *testing.T) {
	s := &Store{Dir: filepath.Join(t.TempDir(), "never-made")}
	runs, err := s.List()
	if err != nil || len(runs) != 0 {
		t.Fatalf("%v, %v", runs, err)
	}
}

func TestAddWritePersistsAndIsSafeFromManyGoroutines(t *testing.T) {
	s := newStore(t)
	run, _ := s.Create(rec("a"))
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run.AddWrite(Write{Tool: "slicer", Root: "/r", Argv: []string{"note", fmt.Sprint(i)}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	reopened, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(reopened.Snapshot().Writes); n != 20 {
		t.Fatalf("%d writes persisted, want 20", n)
	}
}

func TestSnapshotIsACopy(t *testing.T) {
	s := newStore(t)
	run, _ := s.Create(rec("a"))
	run.AddWrite(Write{Tool: "git", Argv: []string{"commit"}})
	snap := run.Snapshot()
	snap.Writes[0].Argv[0] = "changed"
	snap.Writes = append(snap.Writes, Write{})
	if got := run.Snapshot().Writes; len(got) != 1 || got[0].Argv[0] != "commit" {
		t.Fatalf("a caller changed the record through its snapshot: %+v", got)
	}
}

func TestPruneKeepsTheLatestFinishedAndOnlyRemovesLanded(t *testing.T) {
	s := newStore(t)
	mk := func(id, state string) {
		r := rec(id)
		r.State = state
		if _, err := s.Create(r); err != nil {
			t.Fatal(err)
		}
	}
	mk("r1", StateCommitted) // oldest
	mk("r2", StateStopped)
	mk("r3", StateCommitted)
	mk("r4", StatePaused) // not finished
	mk("r5", StateCommitted)
	mk("r6", StateImplement) // active
	exists := func(id string) bool {
		_, err := os.Stat(filepath.Join(s.Dir, id))
		return err == nil
	}

	removed, err := s.Prune(2, 0, nil)
	if err != nil || len(removed) != 0 {
		t.Fatalf("a nil landed predicate must remove nothing: %v, %v", removed, err)
	}

	landed := func(r Record) bool { return r.ID != "r2" } // r2's branch is not landed
	removed, err = s.Prune(2, 0, landed)
	if err != nil {
		t.Fatal(err)
	}
	// Finished runs: r1, r2, r3, r5. The latest 2 (r3, r5) stay; r1 and r2 are
	// the excess, and only r1 is landed.
	if want := []string{"r1"}; !reflect.DeepEqual(removed, want) {
		t.Fatalf("removed %v, want %v", removed, want)
	}
	for id, want := range map[string]bool{"r1": false, "r2": true, "r3": true, "r4": true, "r5": true, "r6": true} {
		if exists(id) != want {
			t.Errorf("run %s present = %v, want %v", id, exists(id), want)
		}
	}
}

func TestDefaultDirHonorsXDGStateHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/x/state")
	got, err := DefaultDir()
	if err != nil || got != "/x/state/ork/runs" {
		t.Fatalf("%q, %v", got, err)
	}
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/h")
	if got, err := DefaultDir(); err != nil || got != "/h/.local/state/ork/runs" {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestPruneRemovesRoleTMPDIRWithRun(t *testing.T) {
	s := newStore(t)
	shortPath := func(id string) string {
		runKey := sha256.Sum256([]byte(id))
		roleKey := sha256.Sum256([]byte("implementer-1"))
		return filepath.Join(filepath.Dir(s.Dir), "t", fmt.Sprintf("%x", runKey[:8]), fmt.Sprintf("%x", roleKey[:8]))
	}
	for _, tc := range []struct{ id, state string }{
		{"old", StateCommitted}, {"unlanded", StateCommitted}, {"active", StateImplement}, {"retained", StateCommitted},
	} {
		r := rec(tc.id)
		r.State = tc.state
		if _, err := s.Create(r); err != nil {
			t.Fatal(err)
		}
		dir := shortPath(tc.id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "output"), []byte(tc.id), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Prune(1, 0, func(r Record) bool { return r.ID != "unlanded" }); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "retained"} {
		p := filepath.Join(shortPath(id), "output")
		if _, err := os.ReadFile(p); !os.IsNotExist(err) {
			t.Errorf("pruned or landed run %s output remains: %v", id, err)
		}
	}
	if _, err := s.Open("retained"); err != nil {
		t.Errorf("landed run kept by keep lost its record: %v", err)
	}
	for _, id := range []string{"unlanded", "active"} {
		path := filepath.Join(shortPath(id), "output")
		got, err := os.ReadFile(path)
		if err != nil || string(got) != id {
			t.Errorf("kept run %s lost TMPDIR output: %q, %v", id, got, err)
		}
	}
}

// ---- Writer ----

func TestWriterReportsRunRecordFailure(t *testing.T) {
	run, err := newStore(t).Create(rec("run-a"))
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"x", "--root", "/w/S04"}, Stdout: "ok"})
	boom := errors.New("run record disk full")
	orig := writeTemp
	writeTemp = func(*os.File, []byte) error { return boom }
	t.Cleanup(func() { writeTemp = orig })
	_, err = (Writer{Sink: run}).Run(context.Background(), slicerCmd(fake, "x"))
	if !errors.Is(err, boom) {
		t.Fatalf("write recording failure was hidden: %v", err)
	}
}

func TestWriterDoesNotRetryAnUnrecordedLockedWrite(t *testing.T) {
	run, err := newStore(t).Create(rec("run-a"))
	if err != nil {
		t.Fatal(err)
	}
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"x", "--root", "/w/S04"}, Seq: []clitest.Reply{
		{Stdout: lockedJSON, Exit: 3}, {Stdout: "retried"},
	}})
	boom := errors.New("run record disk full")
	orig := writeTemp
	writeTemp = func(*os.File, []byte) error { return boom }
	t.Cleanup(func() { writeTemp = orig })
	w := Writer{Sink: run, Sleep: (&sleeper{}).Sleep}
	res, _ := w.Run(context.Background(), slicerCmd(fake, "x"))
	if string(res.Stdout) != lockedJSON {
		t.Fatalf("unrecorded write was retried: %q", res.Stdout)
	}
}

const lockedJSON = `{"error":{"code":"locked","message":"another slicer holds the lock","command":"note"}}` + "\n"

type sleeper struct{ delays []time.Duration }

func (s *sleeper) Sleep(ctx context.Context, d time.Duration) error {
	s.delays = append(s.delays, d)
	return ctx.Err()
}

type memSink struct{ writes []Write }

func (m *memSink) AddWrite(w Write) error { m.writes = append(m.writes, w); return nil }

func slicerCmd(fake *clitest.Fake, argv ...string) Cmd {
	return Cmd{Tool: "slicer", Bin: fake.Bin("slicer"), Root: "/w/S04", Argv: argv, Args: append(append([]string{}, argv...), "--root", "/w/S04")}
}

func TestWriterLogsASuccessfulWrite(t *testing.T) {
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"note", "S04", "--root", "/w/S04"}, Stdout: "ok\n"})
	sink := &memSink{}
	clock := &stepClock{next: t0, step: 7 * time.Millisecond}
	w := Writer{Sink: sink, Now: clock.Now, Sleep: (&sleeper{}).Sleep}
	res, err := w.Run(context.Background(), slicerCmd(fake, "note", "S04"))
	if err != nil || string(res.Stdout) != "ok\n" {
		t.Fatalf("%q, %v", res.Stdout, err)
	}
	want := []Write{{At: t0, Tool: "slicer", Root: "/w/S04", Argv: []string{"note", "S04"}, Exit: 0, MS: 7}}
	if !reflect.DeepEqual(sink.writes, want) {
		t.Fatalf("writes %+v\nwant   %+v", sink.writes, want)
	}
}

func TestWriterRetriesALockedExitWithBackoffAndLogsEachAttempt(t *testing.T) {
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"note", "S04", "--root", "/w/S04"}, Seq: []clitest.Reply{
		{Stdout: lockedJSON, Exit: 3}, {Stdout: lockedJSON, Exit: 3}, {Stdout: "ok\n"},
	}})
	sink := &memSink{}
	sl := &sleeper{}
	clock := &stepClock{next: t0, step: time.Millisecond}
	w := Writer{Sink: sink, Now: clock.Now, Sleep: sl.Sleep, Backoff: []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond}}
	res, err := w.Run(context.Background(), slicerCmd(fake, "note", "S04"))
	if err != nil || string(res.Stdout) != "ok\n" {
		t.Fatalf("%q, %v", res.Stdout, err)
	}
	if want := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}; !reflect.DeepEqual(sl.delays, want) {
		t.Fatalf("delays %v, want %v", sl.delays, want)
	}
	if len(sink.writes) != 3 {
		t.Fatalf("%d entries: %+v", len(sink.writes), sink.writes)
	}
	for i, want := range []struct {
		exit  int
		code  string
		retry int
	}{{3, "locked", 0}, {3, "locked", 1}, {0, "", 2}} {
		g := sink.writes[i]
		if g.Exit != want.exit || g.Code != want.code || g.Retry != want.retry || g.Tool != "slicer" || g.Root != "/w/S04" || g.MS != 1 {
			t.Errorf("entry %d = %+v, want %+v", i, g, want)
		}
	}
	if n := len(fake.CallsTo("slicer")); n != 3 {
		t.Fatalf("the CLI was called %d times, want 3", n)
	}
}

func TestWriterGivesUpAfterTheBackoffIsSpent(t *testing.T) {
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"note", "S04", "--root", "/w/S04"}, Stdout: lockedJSON, Exit: 3})
	sink := &memSink{}
	sl := &sleeper{}
	w := Writer{Sink: sink, Sleep: sl.Sleep, Backoff: []time.Duration{time.Millisecond, time.Millisecond}}
	_, err := w.Run(context.Background(), slicerCmd(fake, "note", "S04"))
	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("err %v", err)
	}
	if len(sink.writes) != 3 || len(sl.delays) != 2 {
		t.Fatalf("%d attempts, %d sleeps; want 3 and 2", len(sink.writes), len(sl.delays))
	}
}

func TestWriterDoesNotRetryOtherFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		out  string
		exit int
	}{
		"state error":            {`{"error":{"code":"state","message":"x","command":"note"}}`, 3},
		"usage":                  {`{"error":{"code":"usage","message":"x","command":"note"}}`, 2},
		"locked text but exit 1": {lockedJSON, 1},
		"no code":                {"plain failure", 3},
	} {
		t.Run(name, func(t *testing.T) {
			fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"note", "S04", "--root", "/w/S04"}, Stdout: tc.out, Exit: tc.exit})
			sink := &memSink{}
			sl := &sleeper{}
			w := Writer{Sink: sink, Sleep: sl.Sleep}
			if _, err := w.Run(context.Background(), slicerCmd(fake, "note", "S04")); err == nil {
				t.Fatal("expected an error")
			}
			if len(sink.writes) != 1 || len(sl.delays) != 0 || sink.writes[0].Exit != tc.exit {
				t.Fatalf("attempts %+v, sleeps %v", sink.writes, sl.delays)
			}
		})
	}
}

func TestWriterStopsRetryingWhenTheContextEnds(t *testing.T) {
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"note", "S04", "--root", "/w/S04"}, Stdout: lockedJSON, Exit: 3})
	sink := &memSink{}
	ctx, cancel := context.WithCancel(context.Background())
	w := Writer{Sink: sink, Sleep: func(ctx context.Context, d time.Duration) error { cancel(); return ctx.Err() }}
	_, err := w.Run(ctx, slicerCmd(fake, "note", "S04"))
	if !errors.Is(err, context.Canceled) || len(sink.writes) != 1 {
		t.Fatalf("err %v, %d attempts", err, len(sink.writes))
	}
}

func TestWriterLogsACallThatCouldNotStart(t *testing.T) {
	sink := &memSink{}
	w := Writer{Sink: sink}
	_, err := w.Run(context.Background(), Cmd{Tool: "git", Bin: filepath.Join(t.TempDir(), "no-such-git"), Root: "/p", Argv: []string{"commit"}, Args: []string{"-C", "/p", "commit"}})
	if err == nil || len(sink.writes) != 1 {
		t.Fatalf("err %v, writes %+v", err, sink.writes)
	}
	if g := sink.writes[0]; g.Tool != "git" || g.Exit != -1 || g.Error == "" || !reflect.DeepEqual(g.Argv, []string{"commit"}) {
		t.Fatalf("entry %+v", g)
	}
}

func TestWriterWithoutASinkStillRuns(t *testing.T) {
	fake := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"x", "--root", "/w/S04"}, Stdout: "ok"})
	if _, err := (Writer{}).Run(context.Background(), slicerCmd(fake, "x")); err != nil {
		t.Fatal(err)
	}
}

func TestRunJSONIsWrittenAt0600AndAnExisting0644FileIsTightened(t *testing.T) {
	s := newStore(t)
	run, err := s.Create(rec("mode"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(run.Dir(), "run.json")
	mode := func() os.FileMode {
		t.Helper()
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}
	if got := mode(); got != 0o600 {
		t.Errorf("new run.json mode %o, want 600", got)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run.Update(func(r *Record) { r.Round = 2 }); err != nil {
		t.Fatal(err)
	}
	if got := mode(); got != 0o600 {
		t.Errorf("rewritten run.json mode %o, want 600", got)
	}
}

func TestPruneKeepsTheLatestHundredFinishedRuns(t *testing.T) {
	s := newStore(t)
	for i := 0; i < 103; i++ {
		r := rec(fmt.Sprintf("r%03d", i))
		r.State = StateCommitted
		if _, e := s.Create(r); e != nil {
			t.Fatal(e)
		}
	}
	removed, e := s.Prune(100, 0, func(Record) bool { return true })
	if e != nil || !reflect.DeepEqual(removed, []string{"r000", "r001", "r002"}) {
		t.Fatalf("removed=%v err=%v", removed, e)
	}
	all, e := s.List()
	if e != nil || len(all) != 100 {
		t.Fatalf("retained=%d err=%v", len(all), e)
	}
}

// A finished run beyond the keep count stays while its update is within the
// age, and goes once it is older (adj 1050). The update counts, not the
// creation.
func TestPruneKeepsRunsUpdatedWithinTheAge(t *testing.T) {
	const age = 8 * 24 * time.Hour
	s := newStore(t)
	now := t0
	s.Now = func() time.Time { return now }
	mk := func(id string, ago time.Duration) *Run {
		now = t0.Add(-ago)
		r := rec(id)
		r.State = StateCommitted
		run, err := s.Create(r)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	touched := mk("touched", 30*24*time.Hour)
	mk("old", age+time.Minute)
	mk("recent", age-time.Minute)
	mk("newest", time.Hour)
	now = t0.Add(-time.Hour)
	if err := touched.Update(func(r *Record) { r.Round = 2 }); err != nil {
		t.Fatal(err)
	}
	landed := func(Record) bool { return true }
	now = t0
	removed, err := s.Prune(1, age, landed)
	if err != nil || !reflect.DeepEqual(removed, []string{"old"}) {
		t.Fatalf("removed=%v err=%v, want only old", removed, err)
	}
	now = t0.Add(2 * time.Minute)
	removed, err = s.Prune(1, age, landed)
	if err != nil || !reflect.DeepEqual(removed, []string{"recent"}) {
		t.Fatalf("removed=%v err=%v, want only recent", removed, err)
	}
}

// A landed run's role temp root and refs dir go on every pass, whatever keep
// and age say; its run directory stays until retention removes it (adj 1056).
func TestPruneRemovesLandedTempRootsItKeeps(t *testing.T) {
	s := newStore(t)
	age := 7 * 24 * time.Hour
	stateRoot := filepath.Dir(s.Dir)
	now := t0
	s.Now = func() time.Time { return now }
	mk := func(id, state string, ago time.Duration) {
		now = t0.Add(-ago)
		r := rec(id)
		r.State = state
		if _, err := s.Create(r); err != nil {
			t.Fatal(err)
		}
		role := RoleTMPDir(stateRoot, id, "implementer", 1)
		if err := os.MkdirAll(role, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(role, "output"), []byte(id), 0o600); err != nil {
			t.Fatal(err)
		}
		refs := RunRefsDir(stateRoot, id)
		if err := os.MkdirAll(refs, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(refs, "base"), []byte(id), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mk("old", StateCommitted, age+time.Minute)
	mk("young", StateCommitted, 3*time.Hour)
	mk("unlanded", StateCommitted, 2*time.Hour)
	mk("stopped", StateStopped, 90*time.Minute)
	mk("kept", StateCommitted, time.Hour)
	mk("active", StateImplement, 30*time.Minute)
	now = t0

	landed := func(r Record) bool { return r.ID != "unlanded" && r.ID != "stopped" }
	removed, err := s.Prune(1, age, landed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(removed, []string{"old"}) {
		t.Fatalf("removed=%v, want [old]", removed)
	}
	for _, id := range []string{"old", "young", "kept"} {
		if _, err := os.Stat(roleTempRoot(stateRoot, id)); !os.IsNotExist(err) {
			t.Errorf("landed run %s temp root remains: %v", id, err)
		}
	}
	for _, id := range []string{"young", "kept"} {
		if _, err := s.Open(id); err != nil {
			t.Errorf("kept run %s record lost: %v", id, err)
		}
	}
	for _, id := range []string{"unlanded", "stopped", "active"} {
		if _, err := os.Stat(roleTempRoot(stateRoot, id)); err != nil {
			t.Errorf("non-landed run %s temp root removed: %v", id, err)
		}
		if _, err := s.Open(id); err != nil {
			t.Errorf("non-landed run %s record lost: %v", id, err)
		}
	}
}

// ork:passes-on-base
func TestPruneCallsLandedOncePerRun(t *testing.T) {
	s := newStore(t)
	for i := 0; i < 4; i++ {
		r := rec(fmt.Sprint(i))
		r.State = StateCommitted
		if _, err := s.Create(r); err != nil {
			t.Fatal(err)
		}
	}
	calls := map[string]int{}
	landed := func(r Record) bool { calls[r.ID]++; return true }
	if _, err := s.Prune(1, 0, landed); err != nil {
		t.Fatal(err)
	}
	for id, n := range calls {
		if n > 1 {
			t.Errorf("landed called %d times for run %s, want at most 1", n, id)
		}
	}
}

// ork:passes-on-base
func TestPruneNilPredicateRetainsFinishedAndActiveRuns(t *testing.T) {
	s := newStore(t)
	stateRoot := filepath.Dir(s.Dir)
	for i, state := range []string{StateCommitted, StateStopped, StateImplement, StatePaused} {
		id := fmt.Sprint(i)
		r := rec(id)
		r.State = state
		if _, err := s.Create(r); err != nil {
			t.Fatal(err)
		}
		role := RoleTMPDir(stateRoot, id, "implementer", 1)
		if err := os.MkdirAll(role, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(role, "output"), []byte(id), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := s.Prune(0, 0, nil)
	if err != nil || len(removed) != 0 {
		t.Fatalf("nil predicate removed=%v err=%v", removed, err)
	}
	all, err := s.List()
	if err != nil || len(all) != 4 {
		t.Fatalf("retained=%d err=%v", len(all), err)
	}
	for i := 0; i < 4; i++ {
		id := fmt.Sprint(i)
		got, err := os.ReadFile(filepath.Join(RoleTMPDir(stateRoot, id, "implementer", 1), "output"))
		if err != nil || string(got) != id {
			t.Errorf("nil predicate lost run %s temp root output: %q, %v", id, got, err)
		}
	}
}

func TestDismissedAtRoundTrips(t *testing.T) {
	s := newStore(t)
	record := rec("dismiss")
	record.State = StateStopped
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.Dir(), "run.json")
	if strings.Contains(readFile(t, path), "dismissed_at") {
		t.Fatal("zero dismissal was written")
	}
	if err := r.Dismiss(); err != nil {
		t.Fatal(err)
	}
	first := r.Snapshot()
	if first.DismissedAt != t0.Add(time.Minute) || first.Version != 1 {
		t.Fatalf("dismissal: %+v", first)
	}
	if err := r.Dismiss(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, r.Snapshot()) {
		t.Fatal("second dismissal changed record")
	}
	opened, err := s.Open("dismiss")
	if err != nil || !reflect.DeepEqual(first, opened.Snapshot()) {
		t.Fatalf("reopen: %v", err)
	}
}

func TestRecordWaveNameRoundTrips(t *testing.T) {
	s := newStore(t)
	record := rec("named")
	record.Wave = "wave-20261101-120000-abcd"
	record.WaveName = "pair-a"
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(r.Dir(), "run.json")), `"wave_name": "pair-a"`) {
		t.Fatal("wave_name was not written")
	}
	opened, err := s.Open("named")
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.Snapshot(); got.WaveName != "pair-a" || got.Wave != record.Wave || got.Version != 1 {
		t.Fatalf("reopened: %+v", got)
	}
}

func TestRecordWithoutWaveNameStillLoads(t *testing.T) {
	s := newStore(t)
	r, err := s.Create(rec("plain"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, filepath.Join(r.Dir(), "run.json")), "wave_name") {
		t.Fatal("empty wave name was written")
	}
	const raw = `{"version":1,"id":"old","wave":"wave-20261101-120000-abcd","state":"stopped"}`
	if err := os.MkdirAll(s.RunDir("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.RunDir("old"), "run.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := s.Open("old")
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.Snapshot(); got.WaveName != "" || got.Wave != "wave-20261101-120000-abcd" {
		t.Fatalf("old record: %+v", got)
	}
}

func TestFindingLedgerQuestionRoundTrips(t *testing.T) {
	s := newStore(t)
	record := rec("ledger")
	record.Findings = []Finding{
		{Kind: FindingOwner, Title: "Which cap?", LedgerQuestion: "q3"},
		{Kind: FindingOwner, Title: "No id"},
	}
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	raw := readFile(t, filepath.Join(r.Dir(), "run.json"))
	if !strings.Contains(raw, `"ledger_question": "q3"`) || strings.Count(raw, "ledger_question") != 1 {
		t.Fatalf("ledger_question is written once, for the finding that has one:\n%s", raw)
	}
	opened, err := s.Open("ledger")
	if err != nil {
		t.Fatal(err)
	}
	got := opened.Snapshot()
	if got.Version != 1 || len(got.Findings) != 2 || got.Findings[0].LedgerQuestion != "q3" || got.Findings[1].LedgerQuestion != "" {
		t.Fatalf("reopened: %+v", got)
	}

	// A run.json from before the field still loads.
	const old = `{"version":1,"id":"old","state":"stopped","findings":[{"kind":"owner","title":"T","text":"x","role":"reviewer","round":1,"at":"2026-10-19T16:12:00Z"}]}`
	if err := os.MkdirAll(s.RunDir("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.RunDir("old"), "run.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err = s.Open("old")
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.Snapshot(); len(got.Findings) != 1 || got.Findings[0].Title != "T" || got.Findings[0].LedgerQuestion != "" {
		t.Fatalf("old record: %+v", got)
	}
}

func TestDismissRefusesUnstoppedRuns(t *testing.T) {
	for _, state := range []string{StatePaused, StateImplement, StateCommitted, StateAwaitingApproval, StateQueued} {
		t.Run(state, func(t *testing.T) {
			s := newStore(t)
			record := rec("a")
			record.State = state
			r, err := s.Create(record)
			if err != nil {
				t.Fatal(err)
			}
			before := readFile(t, filepath.Join(r.Dir(), "run.json"))
			if err := r.Dismiss(); !errors.Is(err, ErrNotStopped) {
				t.Fatalf("Dismiss: %v", err)
			}
			if !r.Snapshot().DismissedAt.IsZero() || readFile(t, filepath.Join(r.Dir(), "run.json")) != before {
				t.Fatal("refused dismissal changed record")
			}
		})
	}
}

func TestRetentionKeepsDismissedRuns(t *testing.T) {
	s := newStore(t)
	record := rec("a")
	record.State = StateStopped
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Dismiss(); err != nil {
		t.Fatal(err)
	}
	for _, landed := range []func(Record) bool{nil, func(Record) bool { return false }} {
		removed, err := s.Prune(0, 0, landed)
		if err != nil || len(removed) != 0 {
			t.Fatalf("Prune: %v %v", removed, err)
		}
		if _, err := s.Open("a"); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := s.Prune(0, 0, func(Record) bool { return true })
	if err != nil || !reflect.DeepEqual(removed, []string{"a"}) {
		t.Fatalf("Prune: %v %v", removed, err)
	}
}

func TestDismissedAtStrictKeys(t *testing.T) {
	s := newStore(t)
	if err := os.MkdirAll(s.RunDir("a"), 0o755); err != nil {
		t.Fatal(err)
	}
	const raw = `{"version":1,"id":"a","state":"stopped","dismissed_at":"2026-10-19T16:12:00Z"}`
	if err := os.WriteFile(filepath.Join(s.RunDir("a"), "run.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	if r.Snapshot().DismissedAt != t0 {
		t.Fatal("missing dismissal")
	}
	// The pre-S34 fields present in this hand-written record.
	var old struct {
		Version int
		ID      string
		State   string
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&old); err == nil || !strings.Contains(err.Error(), "dismissed_at") {
		t.Fatalf("old decoder: %v", err)
	}
}

func TestDismissWriteFailureRollsBack(t *testing.T) {
	s := newStore(t)
	record := rec("a")
	record.State = StateStopped
	r, err := s.Create(record)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Snapshot()
	orig := writeTemp
	defer func() { writeTemp = orig }()
	boom := errors.New("disk full")
	writeTemp = func(*os.File, []byte) error { return boom }
	if err := r.Dismiss(); !errors.Is(err, boom) {
		t.Fatalf("Dismiss: %v", err)
	}
	if !reflect.DeepEqual(before, r.Snapshot()) {
		t.Fatal("failed write changed record")
	}
	opened, err := s.Open("a")
	if err != nil || !reflect.DeepEqual(before, opened.Snapshot()) {
		t.Fatalf("disk changed: %v", err)
	}
}

func TestBudgetPendingRoundTrip(t *testing.T) {
	s := newStore(t)
	r := rec("budget")
	r.State = StatePaused
	r.Pending = &Pending{Kind: PendingBudget, State: StateReview, Role: "reviewer", Round: 2, Reason: "token budget 9000 reached (9100 used)"}
	if _, err := s.Create(r); err != nil {
		t.Fatal(err)
	}
	opened, err := s.Open(r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.Snapshot(); !reflect.DeepEqual(got.Pending, r.Pending) {
		t.Fatalf("pending: %+v", got.Pending)
	}
}

// A cleaned run is one whose worktree and branch are gone (S95): the cleanup
// key marks it, and a run that ork landed with a clean cleanup is cleaned too.
// The field is additive, so the version stays 1.
func TestCleanedAtRoundTripsAndKeepsVersion(t *testing.T) {
	s := newStore(t)
	r, err := s.Create(rec("a"))
	if err != nil {
		t.Fatal(err)
	}
	if raw := readFile(t, filepath.Join(r.Dir(), "run.json")); strings.Contains(raw, "cleaned_at") {
		t.Fatalf("cleaned_at written before a cleanup:\n%s", raw)
	}
	if r.Snapshot().Cleaned() {
		t.Fatal("a new run reads as cleaned")
	}
	if err := r.Update(func(rec *Record) { rec.State = StateCommitted; rec.CleanedAt = t0 }); err != nil {
		t.Fatal(err)
	}
	again, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	got := again.Snapshot()
	if !got.CleanedAt.Equal(t0) || !got.Cleaned() || got.Version != 1 {
		t.Fatalf("cleaned at %v, cleaned %v, version %d", got.CleanedAt, got.Cleaned(), got.Version)
	}
	if raw := readFile(t, filepath.Join(r.Dir(), "run.json")); !strings.Contains(raw, `"cleaned_at": "2026-10-19T16:12:00Z"`) {
		t.Fatalf("cleaned_at missing:\n%s", raw)
	}
}

// A run the daemon marks cleaned although ork never cleaned it keeps the why in
// its own field, and the reason of a landed run is not touched (S263). The
// field is additive, so the version stays 1.
func TestCleanedReasonRoundTripsApartFromReason(t *testing.T) {
	s := newStore(t)
	r, err := s.Create(rec("a"))
	if err != nil {
		t.Fatal(err)
	}
	if raw := readFile(t, filepath.Join(r.Dir(), "run.json")); strings.Contains(raw, "cleaned_reason") {
		t.Fatalf("cleaned_reason written before a mark:\n%s", raw)
	}
	if err := r.Update(func(rec *Record) {
		rec.State = StateCommitted
		MarkCleanedWith(rec, t0, "branch s63 is gone and not merged into HEAD")
	}); err != nil {
		t.Fatal(err)
	}
	again, err := s.Open("a")
	if err != nil {
		t.Fatal(err)
	}
	got := again.Snapshot()
	if got.CleanedReason != "branch s63 is gone and not merged into HEAD" || got.Reason != "" || !got.Cleaned() || got.Version != 1 {
		t.Fatalf("cleaned reason %q, reason %q, cleaned %v, version %d", got.CleanedReason, got.Reason, got.Cleaned(), got.Version)
	}
	if raw := readFile(t, filepath.Join(r.Dir(), "run.json")); !strings.Contains(raw, `"cleaned_reason": "branch s63 is gone and not merged into HEAD"`) {
		t.Fatalf("cleaned_reason missing:\n%s", raw)
	}
	// An empty reason keeps the one recorded.
	again2 := again.Snapshot()
	MarkCleaned(&again2, t0)
	if again2.CleanedReason == "" {
		t.Error("MarkCleaned dropped the recorded cleaned reason")
	}
}

func TestCleanedReadsLandedRunsWithoutAFailedCleanup(t *testing.T) {
	landed := Record{State: StateCommitted, LandedAt: t0}
	failed := Record{State: StateCommitted, LandedAt: t0, Reason: "landed; cleanup failed at git branch -d s63: X"}
	cases := []struct {
		name string
		rec  Record
		want bool
	}{
		{"committed, not landed, not cleaned", Record{State: StateCommitted}, false},
		{"landed with a clean cleanup", landed, true},
		{"landed, cleanup failed", failed, false},
		{"landed, cleanup failed, then the cleanup key", Record{State: StateCommitted, LandedAt: t0, Reason: failed.Reason, CleanedAt: t0}, true},
		{"cleaned by the key, not landed by ork", Record{State: StateCommitted, CleanedAt: t0}, true},
	}
	for _, c := range cases {
		if got := c.rec.Cleaned(); got != c.want {
			t.Errorf("%s: Cleaned() = %v, want %v", c.name, got, c.want)
		}
	}
}

func waitStamp(t *testing.T, rec Record) time.Time {
	t.Helper()
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		WaitStartedAt time.Time `json:"wait_started_at"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	return wire.WaitStartedAt
}

func TestWaitStartedAtRoundTripAndTransitions(t *testing.T) {
	s := newStore(t)
	r, err := s.Create(rec("wait-age"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(want time.Time) {
		t.Helper()
		loaded, err := s.Open(r.Snapshot().ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range []Record{r.Snapshot(), loaded.Snapshot()} {
			if got := waitStamp(t, record); !got.Equal(want) {
				t.Fatalf("wait_started_at %s, want %s", got, want)
			}
			if record.Version != Version {
				t.Fatalf("version changed: %d", record.Version)
			}
		}
	}
	check(time.Time{})
	var previous time.Time
	for _, state := range []string{StateAwaitingApproval, StateImplement, StatePaused, StateAwaitingApproval, StateStopped} {
		if err := r.Update(func(rec *Record) { rec.State = state }); err != nil {
			t.Fatal(err)
		}
		want := time.Time{}
		if state == StateAwaitingApproval || state == StatePaused {
			want = r.Snapshot().UpdatedAt
			if !want.After(previous) {
				t.Fatal("wait entry did not reset")
			}
			previous = want
		}
		check(want)
		if err := r.Update(func(rec *Record) { rec.Reason = "human check or other metadata update" }); err != nil {
			t.Fatal(err)
		}
		check(want)
	}
}

func TestWaitStartedAtOnCreate(t *testing.T) {
	for _, state := range []string{StateAwaitingApproval, StatePaused} {
		t.Run(state, func(t *testing.T) {
			s := newStore(t)
			initial := rec("waiting")
			initial.State = state
			r, err := s.Create(initial)
			if err != nil {
				t.Fatal(err)
			}
			if got := waitStamp(t, r.Snapshot()); !got.Equal(r.Snapshot().CreatedAt) {
				t.Fatalf("initial wait %s, want creation %s", got, r.Snapshot().CreatedAt)
			}
		})
	}
}

func TestPausedToAwaitingApprovalResetsWaitStartedAt(t *testing.T) {
	s := newStore(t)
	initial := rec("paused-to-approval")
	initial.State = StatePaused
	r, err := s.Create(initial)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Snapshot().WaitStartedAt
	if err := r.Update(func(r *Record) { r.State = StateAwaitingApproval }); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Open(initial.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := loaded.Snapshot()
	if !got.WaitStartedAt.After(before) || !got.WaitStartedAt.Equal(got.UpdatedAt) {
		t.Fatalf("wait did not reset: before %s, after %+v", before, got)
	}
}

func TestCreateClearsWaitStartedAtOutsideWait(t *testing.T) {
	for _, state := range []string{StateSetup, StateImplement, StateStopped, StateCommitted} {
		t.Run(state, func(t *testing.T) {
			s := newStore(t)
			initial := rec("not-waiting")
			initial.State = state
			initial.WaitStartedAt = t0.Add(-time.Hour)
			r, err := s.Create(initial)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := s.Open(initial.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !r.Snapshot().WaitStartedAt.IsZero() || !loaded.Snapshot().WaitStartedAt.IsZero() {
				t.Fatal("non-wait creation retained caller wait timestamp")
			}
		})
	}
}

func TestCheckRecordWritesDeferredOnlyWhenSet(t *testing.T) {
	plain, err := json.Marshal(CheckRecord{Round: 1, Command: "go test ./...", OK: true})
	if err != nil || strings.Contains(string(plain), "deferred") {
		t.Fatalf("a check that deferred nothing has no deferred key: %s, %v", plain, err)
	}
	b, err := json.Marshal(CheckRecord{Round: 1, OK: true, Deferred: []string{"s443 / Why: unknown flag --stdin"}})
	if err != nil || !strings.Contains(string(b), `"deferred":["s443 / Why: unknown flag --stdin"]`) {
		t.Fatalf("deferred key: %s, %v", b, err)
	}
	var back CheckRecord
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back.Deferred, []string{"s443 / Why: unknown flag --stdin"}) {
		t.Fatalf("round trip: %+v, %v", back, err)
	}
}

// S239: the rerun fields are omitted when absent, so an older record and an
// older reader are unaffected.
func TestCheckRecordAttemptsAndFlakyAreOmittedWhenAbsent(t *testing.T) {
	plain, err := json.Marshal(CheckRecord{Round: 1, Command: "go test", OK: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "attempts") || strings.Contains(string(plain), "flaky") {
		t.Errorf("a first-time pass: %s", plain)
	}
	again, err := json.Marshal(CheckRecord{Round: 1, Command: "go test", OK: true, Attempts: 2, Flaky: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"attempts":2`, `"flaky":true`} {
		if !strings.Contains(string(again), want) {
			t.Errorf("a flaky pass lacks %s: %s", want, again)
		}
	}
	var back CheckRecord
	if err := json.Unmarshal([]byte(`{"round":1,"command":"go test","ok":true}`), &back); err != nil || back.Attempts != 0 || back.Flaky {
		t.Errorf("an older record: %+v, %v", back, err)
	}
}

// S701: flaky_tests is omitted when absent, so an older record and an older
// reader are unaffected.
func TestCheckRecordFlakyTestsAreOmittedWhenAbsent(t *testing.T) {
	plain, err := json.Marshal(CheckRecord{Round: 1, Command: "go test", OK: true, Attempts: 2, Flaky: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "flaky_tests") {
		t.Errorf("a record without tests: %s", plain)
	}
	named, err := json.Marshal(CheckRecord{Round: 1, Command: "go test", OK: true, Attempts: 2, Flaky: true, FlakyTests: []string{"TestSecond"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `"flaky_tests":["TestSecond"]`; !strings.Contains(string(named), want) {
		t.Errorf("a record with tests lacks %s: %s", want, named)
	}
	var back CheckRecord
	if err := json.Unmarshal([]byte(`{"round":1,"command":"go test","ok":true,"attempts":2,"flaky":true}`), &back); err != nil || len(back.FlakyTests) != 0 {
		t.Errorf("an older record: %+v, %v", back, err)
	}
}

// An entry whose key the record already holds is skipped (S387, proposed; adj
// 414 feedback.dedupe). A skipped entry does not count against the cap, the
// entries added come back in order, and an entry without a key is never a
// repeat of another.
func TestAddToolFeedbackSkipsARepeatedKey(t *testing.T) {
	var r Record
	entry := func(key, proposal string) ToolFeedback {
		return ToolFeedback{Role: "reviewer", Tool: "slicer", Kind: "friction", Proposal: proposal, Evidence: "e", Key: key}
	}
	added := r.AddToolFeedback([]ToolFeedback{entry("k1", "one"), entry("k1", "one again"), entry("k2", "two")})
	var got, gotAdded []string
	for _, f := range r.ToolFeedback {
		got = append(got, f.Proposal)
	}
	for _, f := range added {
		gotAdded = append(gotAdded, f.Proposal)
	}
	if want := []string{"one", "two"}; !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotAdded, want) {
		t.Fatalf("kept %v, added %v, want %v", got, gotAdded, want)
	}
	// A repeat in a later call is skipped too, and frees no room.
	if more := r.AddToolFeedback([]ToolFeedback{entry("k2", "two later"), entry("k3", "three"), entry("k4", "four")}); len(more) != 1 || more[0].Proposal != "three" {
		t.Fatalf("added %+v, want only three (a repeat is skipped, the cap is 3)", more)
	}
	if len(r.ToolFeedback) != 3 {
		t.Fatalf("kept %+v", r.ToolFeedback)
	}
	var plain Record
	plain.AddToolFeedback([]ToolFeedback{entry("", "a"), entry("", "b")})
	if len(plain.ToolFeedback) != 2 {
		t.Fatalf("entries without a key repeat nothing: %+v", plain.ToolFeedback)
	}
}

// A run keeps at most 3 tool feedback entries, in the order they came
// (relay v12, adj 325 relay.tool-feedback).
func TestAddToolFeedbackKeepsTheFirstThreeInOrder(t *testing.T) {
	var r Record
	entry := func(role, proposal string) ToolFeedback {
		return ToolFeedback{Role: role, Tool: "slicer", Kind: "friction", Proposal: proposal, Evidence: "e"}
	}
	r.AddToolFeedback([]ToolFeedback{entry("implementer", "one"), entry("implementer", "two")})
	r.AddToolFeedback(nil)
	r.AddToolFeedback([]ToolFeedback{entry("reviewer", "three"), entry("reviewer", "four"), entry("gate", "five")})
	var got []string
	for _, f := range r.ToolFeedback {
		got = append(got, f.Role+":"+f.Proposal)
	}
	if want := []string{"implementer:one", "implementer:two", "reviewer:three"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tool feedback %v, want %v", got, want)
	}
	var raw map[string]any
	b, _ := json.Marshal(r)
	json.Unmarshal(b, &raw)
	list, _ := raw["tool_feedback"].([]any)
	if len(list) != 3 || list[0].(map[string]any)["role"] != "implementer" || list[0].(map[string]any)["proposal"] != "one" {
		t.Fatalf("run.json tool_feedback: %v", raw["tool_feedback"])
	}
	if b, _ := json.Marshal(Record{}); strings.Contains(string(b), "tool_feedback") {
		t.Fatalf("an empty record writes tool_feedback: %s", b)
	}
}

// The run's read-only reference copies sit in one refs dir under the run's
// role temp root, beside every role's TMPDIR (S1223, adj 959).
func TestRunRefsDirIsUnderTheRunRoleTempRoot(t *testing.T) {
	const root = "/home/jon/.local/state/ork"
	const run = "ork-20261205-012855-c6d15e83"
	got := RunRefsDir(root, run)
	want := filepath.Join(filepath.Dir(RoleTMPDir(root, run, "implementer", 1)), "refs")
	if got != want {
		t.Fatalf("RunRefsDir = %q, want %q", got, want)
	}
	if other := filepath.Dir(RoleTMPDir(root, run, "reviewer", 3)); filepath.Dir(got) != other {
		t.Fatalf("refs dir %q is not under the run root %q of another role", got, other)
	}
	if RunRefsDir(root, run+"-other") == got {
		t.Fatal("two runs share a refs dir")
	}
}

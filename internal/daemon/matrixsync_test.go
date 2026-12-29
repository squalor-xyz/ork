// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// msyncRig is the fixture of the role matrix sync tests (S2210): a daemon with
// the registered projects ork, the source of the matrix, and p, the target, both
// under root. p is a git repository on main whose matrix files are committed.
// Slicer is a wrapper around the fake: it records the stdin of each dry run in
// dry and of each write in stdin, one JSON line per call. A write also writes
// the matrix files, as slicer does, so that a sync has files to commit.
type msyncRig struct {
	d     *Daemon
	root  string
	src   string
	p     string
	fake  *clitest.Fake
	dry   string
	stdin string
}

// msyncScript is the slicer wrapper. newMsyncRig replaces its placeholders.
const msyncScript = `#!/bin/sh
case " $* " in
*" --dry-run "*) cat >> 'DRY'; printf '\n' >> 'DRY' ;;
*" apply "*) cat >> 'STDIN'; printf '\n' >> 'STDIN' ;;
esac
'FAKE' "$@" || exit $?
case " $* " in
*" relay-roles "*" --render "*) mkdir -p 'ROOT/.slicer/render' && printf '{"after":true}\n' > 'ROOT/.slicer/relay-roles.json' && printf 'after\n' > 'ROOT/.slicer/render/RELAY-ROLES.md' ;;
esac
`

// newMsyncRig builds the fixture under root with the routes given, which go
// before the defaults of runDaemonIn.
func newMsyncRig(t *testing.T, root string, routes ...clitest.Route) *msyncRig {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, key := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(key, "Test")
	}
	for _, key := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "test@example.invalid")
	}
	d, _, p := runDaemonIn(t, root, nil, routes...)
	d.runs.deps.GitBin = "git"
	rig := &msyncRig{d: d, root: root, src: filepath.Join(root, "ork"), p: p.Path, fake: lastFake,
		dry: filepath.Join(root, "dry.jsonl"), stdin: filepath.Join(root, "write.jsonl")}
	for _, dir := range []string{rig.src, rig.p} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	trackingWrite(t, filepath.Join(rig.p, ".slicer", "relay-roles.json"), "{\"before\":true}\n")
	trackingWrite(t, filepath.Join(rig.p, ".slicer", "render", "RELAY-ROLES.md"), "before\n")
	trackingGit(t, rig.p, "init", "-q", "-b", "main")
	trackingGit(t, rig.p, "add", "-A")
	trackingGit(t, rig.p, "commit", "-q", "-m", "init")
	script := strings.NewReplacer("DRY", rig.dry, "STDIN", rig.stdin, "FAKE", rig.fake.Bin("slicer"), "ROOT", rig.p).Replace(msyncScript)
	wrapper := filepath.Join(root, "slicer-wrap")
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	d.runs.deps.Slicer.Bin = wrapper
	rig.saveRegistry(t, func(f *registry.File) {})
	return rig
}

// saveRegistry saves the registry with p and ork, after change.
func (r *msyncRig) saveRegistry(t *testing.T, change func(f *registry.File)) {
	t.Helper()
	noAutoLand := false
	f := &registry.File{Version: registry.Version, Projects: []registry.Project{
		{Name: "p", Path: r.p, CheckCommand: "go test ./...", AutoLand: &noAutoLand},
		{Name: "ork", Path: r.src},
	}}
	change(f)
	if err := registry.Save(r.d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
}

// editP changes the registered project p.
func (r *msyncRig) editP(t *testing.T, change func(p *registry.Project)) {
	t.Helper()
	f, err := registry.Load(r.d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(f.Projects, func(p registry.Project) bool { return p.Name == "p" })
	change(&f.Projects[i])
	if err := registry.Save(r.d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
}

// project reads the registered project p.
func (r *msyncRig) project(t *testing.T) registry.Project {
	t.Helper()
	f, err := registry.Load(r.d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	p, _ := find(f, "p")
	return p
}

// writes are the write applies slicer got, in call order.
func (r *msyncRig) writes(t *testing.T) []copySent { t.Helper(); return msyncSets(t, r.stdin) }

// dries are the dry-run applies slicer got, in call order.
func (r *msyncRig) dries(t *testing.T) []copySent { t.Helper(); return msyncSets(t, r.dry) }

func msyncSets(t *testing.T, path string) []copySent {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []copySent
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var s copySent
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("stdin %q: %v", line, err)
		}
		out = append(out, s)
	}
	return out
}

// commits lists the subjects of p's commits, newest first.
func (r *msyncRig) commits(t *testing.T) []string {
	t.Helper()
	out := trackingGit(t, r.p, "log", "--format=%s")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// msyncMark is the mark of a matrix with the given rows and rules, as p's.
func msyncMark(rows []slicercli.Row, rules []slicercli.Rule) string {
	return matrixMark(registry.Project{Name: "p"}, &slicercli.Matrix{Rows: rows, Rules: rules})
}

// msyncShow answers `relay-roles show` of path: the replies in order, the last
// one for every call past the end.
func msyncShow(path string, replies ...clitest.Reply) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show", "--json", "--root", path}, Seq: replies}
}

// msyncBody is a `relay-roles show` reply with the matrix.
func msyncBody(t *testing.T, rows []slicercli.Row, rules []slicercli.Rule) clitest.Reply {
	t.Helper()
	return clitest.Reply{Stdout: showBody(t, "rev", rows, rules)}
}

// msyncMissing is the reply of `relay-roles show` for a project with no matrix.
var msyncMissing = clitest.Reply{Exit: 2, Stdout: `{"error":{"code":"no_relay_roles","message":"no matrix"}}`}

// msyncDry answers the dry runs of path: the replies in order.
func msyncDry(path string, replies ...clitest.Reply) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "apply", "--stdin", "--dry-run", "--json", "--root", path}, Seq: replies}
}

// msyncWriteRoute answers the writes of path.
func msyncWriteRoute(path string, replies ...clitest.Reply) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "apply", "--stdin", "--render", "--json", "--root", path}, Seq: replies}
}

// msyncInit answers `relay-roles init` of path.
func msyncInit(path string) clitest.Route {
	return clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "init", "--render", "--json", "--root", path}, Stdout: `{}`}
}

// The matrices of the sync tests. ork's are srcRows and srcRules (the copy
// tests' fixture): r1 and r2 are ork's rows, r3 is ork's spec check row, and u2
// names it. p's matrix has r11 and r12, which are ork's r1 and r2 as they stand,
// its own spec check row r19 named by u6, and u3, ork's rule u1.
func msyncTargetRows() []slicercli.Row {
	return []slicercli.Row{
		cRow("r11", "implementer", "Codex", "gpt-x"),
		cRow("r12", "reviewer", "Claude Code", "opus"),
		cRow("r19", "reviewer", "Codex", "target-spec"),
	}
}

func msyncTargetRules() []slicercli.Rule {
	return []slicercli.Rule{
		{ID: "u3", Text: copySourceRule},
		{ID: "u6", Text: "The spec check runs the Spec check row (r19)."},
	}
}

// msyncSourceNew is ork's matrix after it gained the row r4.
func msyncSourceNew() []slicercli.Row {
	return append(slices.Clone(srcRows), cRow("r4", "implementer", "Codex", "gpt-y"))
}

// msyncAfter is p's matrix after a sync that adds ork's row r4 as r13.
func msyncAfter() []slicercli.Row {
	return []slicercli.Row{
		cRow("r11", "implementer", "Codex", "gpt-x"),
		cRow("r12", "reviewer", "Claude Code", "opus"),
		cRow("r19", "reviewer", "Codex", "target-spec"),
		cRow("r13", "implementer", "Codex", "gpt-y"),
	}
}

// msyncAddR13 is the dry run and the write of the sync that adds r13.
func msyncAddR13(p string) []clitest.Route {
	return []clitest.Route{
		msyncDry(p, dryReply("rev1", true, "add r13")),
		msyncWriteRoute(p, dryReply("rev1", true, "add r13")),
	}
}

func TestMatrixSyncWritesAndCommitsASourceChange(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	// p also has the UI pass row r20 and the rule u7 that names it: the sync keeps both.
	rows := append(msyncTargetRows(), cRow("r20", "reviewer", "Codex", "target-ui"))
	rules := append(msyncTargetRules(), slicercli.Rule{ID: "u7", Text: "The UI pass runs the UI pass row (r20)."})
	after := append(msyncAfter(), cRow("r20", "reviewer", "Codex", "target-ui"))
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		msyncShow(p, msyncBody(t, rows, rules), msyncBody(t, after, rules)),
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = msyncMark(rows, rules) })
	if reason, err := rig.d.matrixSync(context.Background(), "p"); err != nil || reason != "" {
		t.Fatalf("sync: reason %q, error %v", reason, err)
	}
	writes := rig.writes(t)
	if len(writes) != 1 || writes[0].Expect != "rev1" {
		t.Fatalf("writes %+v, want one write that expects the dry run's revision rev1", writes)
	}
	kept := map[string]bool{}
	for _, row := range writes[0].Replace.Rows {
		if id, _ := row["id"].(string); id != "" {
			kept[id] = true
		}
	}
	if !kept["r19"] || !kept["r20"] {
		t.Errorf("write rows %v do not keep the own check rows r19 and r20", kept)
	}
	got := writes[0].Replace.Rules
	if len(got) == 0 || got[0].ID != "u6" {
		t.Errorf("write rules %+v, want u6 kept first", got)
	}
	ui := false
	for _, r := range got {
		ui = ui || r.ID == "u7" && r.Text == "The UI pass runs the UI pass row (r20)."
	}
	if !ui {
		t.Errorf("write rules %+v, want the UI pass rule u7 kept", got)
	}
	pr := rig.project(t)
	if pr.MatrixMark != msyncMark(after, rules) || pr.MatrixDrifted {
		t.Errorf("mark %q drifted %v after the sync", pr.MatrixMark, pr.MatrixDrifted)
	}
	if got := trackingGit(t, p, "log", "-1", "--format=%s"); got != engine.MatrixSyncSubject {
		t.Errorf("last commit %q, want %q", got, engine.MatrixSyncSubject)
	}
	files := trackingGit(t, p, "show", "--name-only", "--format=", "HEAD")
	for _, rel := range matrixFiles {
		if !strings.Contains(files, rel) {
			t.Errorf("sync commit holds %q, without %s", files, rel)
		}
	}
}

func TestMatrixSyncCommitsOnlyItsOwnFiles(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules()), msyncBody(t, msyncAfter(), msyncTargetRules())),
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = msyncMark(msyncTargetRows(), msyncTargetRules()) })
	trackingWrite(t, filepath.Join(p, "notes.txt"), "mine\n")
	trackingWrite(t, filepath.Join(p, ".slicer", "log.jsonl"), "{}\n")
	if reason, err := rig.d.matrixSync(context.Background(), "p"); err != nil || reason != "" {
		t.Fatalf("sync: reason %q, error %v", reason, err)
	}
	files := trackingGit(t, p, "show", "--name-only", "--format=", "HEAD")
	if strings.Contains(files, "notes.txt") || strings.Contains(files, "log.jsonl") {
		t.Fatalf("the sync commit holds %q, which was dirty before the sync", files)
	}
	left := trackingGit(t, p, "status", "--porcelain=v1", "--untracked-files=all")
	if !strings.Contains(left, "?? notes.txt") || !strings.Contains(left, "?? .slicer/log.jsonl") {
		t.Errorf("status after the sync %q, want both files still dirty", left)
	}
}

func TestMatrixSyncReportsDriftAndWritesNothing(t *testing.T) {
	edited := slices.Clone(msyncTargetRows())
	edited[0].Note = "edited here"
	for _, tc := range []struct {
		name string
		mark string
		rows []slicercli.Row
	}{
		{"an edited row with a stored mark", msyncMark(msyncTargetRows(), msyncTargetRules()), edited},
		{"no mark with a differing matrix", "", msyncTargetRows()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			routes := append([]clitest.Route{
				msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
				msyncShow(p, msyncBody(t, tc.rows, msyncTargetRules())),
			}, msyncAddR13(p)...)
			rig := newMsyncRig(t, root, routes...)
			rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = tc.mark })
			reason, err := rig.d.matrixSync(context.Background(), "p")
			if err != nil || reason == "" {
				t.Fatalf("sync: reason %q, error %v; want the drift as a reason", reason, err)
			}
			if pr := rig.project(t); !pr.MatrixDrifted {
				t.Fatal("the project is not marked drifted")
			}
			if n := len(rig.writes(t)); n != 0 {
				t.Fatalf("%d writes to a drifted matrix", n)
			}
			before := len(rig.fake.CallsTo("slicer"))
			if _, err := rig.d.matrixSync(context.Background(), "p"); err != nil {
				t.Fatal(err)
			}
			if n := len(rig.fake.CallsTo("slicer")); n != before {
				t.Errorf("a later sync of the drifted project made %d slicer calls", n-before)
			}
		})
	}
}

func TestMatrixSyncRecordsTheMarkWhenTheMatrixAlreadyMatches(t *testing.T) {
	for _, tc := range []struct {
		name, mark string
	}{
		{"no mark", ""},
		{"a stale mark", "sha256:stale"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			rig := newMsyncRig(t, root,
				msyncShow(root+"/ork", msyncBody(t, srcRows, srcRules)),
				msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
				msyncDry(p, dryReply("rev1", false)),
			)
			rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = tc.mark })
			if reason, err := rig.d.matrixSync(context.Background(), "p"); err != nil || reason != "" {
				t.Fatalf("sync: reason %q, error %v", reason, err)
			}
			if n := len(rig.writes(t)); n != 0 {
				t.Fatalf("%d writes for a matrix that already matches", n)
			}
			pr := rig.project(t)
			if pr.MatrixDrifted || pr.MatrixMark != msyncMark(msyncTargetRows(), msyncTargetRules()) {
				t.Errorf("mark %q drifted %v, want the matrix's mark and no drift", pr.MatrixMark, pr.MatrixDrifted)
			}
		})
	}
}

func TestMatrixSyncOwnRowEditIsNotDrift(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	edited := slices.Clone(msyncTargetRows())
	edited[2].Note = "my own spec check"
	after := msyncAfter()
	after[2].Note = "my own spec check"
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		msyncShow(p, msyncBody(t, edited, msyncTargetRules()), msyncBody(t, after, msyncTargetRules())),
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = msyncMark(msyncTargetRows(), msyncTargetRules()) })
	if reason, err := rig.d.matrixSync(context.Background(), "p"); err != nil || reason != "" {
		t.Fatalf("sync: reason %q, error %v", reason, err)
	}
	writes := rig.writes(t)
	if len(writes) != 1 {
		t.Fatalf("%d writes, want the sync to go on", len(writes))
	}
	var note string
	for _, row := range writes[0].Replace.Rows {
		if row["id"] == "r19" {
			note, _ = row["note"].(string)
		}
	}
	if note != "my own spec check" {
		t.Errorf("own spec check row note %q, want the edit kept", note)
	}
	if rig.project(t).MatrixDrifted {
		t.Error("an edit to the own spec check row drifted the matrix")
	}
}

func TestMatrixSyncGivesAMissingMatrixOrSpecCheckRowTheSources(t *testing.T) {
	// A plan that copies a rule naming a row slicer adds dry-runs twice, and each
	// dry run names the rows it adds in the same order.
	threeAdds := dryReply("rev1", true, "add r21", "add r22", "add r23")
	fourAdds := dryReply("rev1", true, "add r21", "add r22", "add r23", "add r24")
	oneAdd := dryReply("rev1", true, "add r25")
	// ork's matrix with the UI pass row r4 and the rule u3 that names it.
	uiRows := append(slices.Clone(srcRows), cRow("r4", "reviewer", "Claude Code", "ui"))
	uiRules := append(slices.Clone(srcRules), slicercli.Rule{ID: "u3", Text: "The UI pass runs the UI pass row (r4)."})
	const specRule = "The spec check runs the Spec check row (r23)."
	for _, tc := range []struct {
		name      string
		src       clitest.Reply
		target    []clitest.Reply
		mark      string
		routes    []clitest.Route
		wantRules []string
		wantRows  int // 0 when the written rows are not checked
	}{
		{
			name:   "no matrix is initialised with ork's rows and rules",
			src:    msyncBody(t, srcRows, srcRules),
			target: []clitest.Reply{msyncMissing, msyncBody(t, srcRows, srcRules)},
			routes: []clitest.Route{
				msyncDry("", threeAdds),
				msyncWriteRoute("", threeAdds),
			},
			wantRules: []string{copySourceRule, specRule},
			wantRows:  3,
		},
		{
			name: "a marked target with no spec check rule gets ork's spec check row and rule",
			src:  msyncBody(t, srcRows, srcRules),
			target: []clitest.Reply{msyncBody(t,
				[]slicercli.Row{cRow("r11", "implementer", "Codex", "gpt-x"), cRow("r12", "reviewer", "Claude Code", "opus")},
				[]slicercli.Rule{{ID: "u3", Text: copySourceRule}})},
			mark: msyncMark([]slicercli.Row{cRow("r11", "implementer", "Codex", "gpt-x"), cRow("r12", "reviewer", "Claude Code", "opus")},
				[]slicercli.Rule{{ID: "u3", Text: copySourceRule}}),
			routes: []clitest.Route{
				msyncDry("", oneAdd),
				msyncWriteRoute("", oneAdd),
			},
			wantRules: []string{copySourceRule, "The spec check runs the Spec check row (r25)."},
		},
		{
			name:   "no matrix is initialised with ork's UI pass row and its rule",
			src:    msyncBody(t, uiRows, uiRules),
			target: []clitest.Reply{msyncMissing, msyncBody(t, uiRows, uiRules)},
			routes: []clitest.Route{
				msyncDry("", fourAdds),
				msyncWriteRoute("", fourAdds),
			},
			wantRules: []string{copySourceRule, specRule, "The UI pass runs the UI pass row (r24)."},
			wantRows:  4,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			routes := []clitest.Route{msyncShow(root+"/ork", tc.src), msyncShow(p, tc.target...), msyncInit(p)}
			for _, r := range tc.routes {
				r.Args = slices.Replace(slices.Clone(r.Args), len(r.Args)-1, len(r.Args), p)
				routes = append(routes, r)
			}
			rig := newMsyncRig(t, root, routes...)
			rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = tc.mark })
			if reason, err := rig.d.matrixSync(context.Background(), "p"); err != nil || reason != "" {
				t.Fatalf("sync: reason %q, error %v", reason, err)
			}
			writes := rig.writes(t)
			if len(writes) != 1 {
				t.Fatalf("%d writes, want 1", len(writes))
			}
			var texts []string
			for _, r := range writes[0].Replace.Rules {
				texts = append(texts, r.Text)
			}
			if !slices.Equal(texts, tc.wantRules) {
				t.Errorf("rules %q, want %q", texts, tc.wantRules)
			}
			if got := len(writes[0].Replace.Rows); tc.wantRows != 0 && got != tc.wantRows {
				t.Errorf("%d rows written, want %d", got, tc.wantRows)
			}
			if got := trackingGit(t, p, "log", "-1", "--format=%s"); got != engine.MatrixSyncSubject {
				t.Errorf("last commit %q, want the sync", got)
			}
		})
	}
}

func TestMatrixSyncRemovesTheExampleMatrixWhenTheApplyFails(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	rig := newMsyncRig(t, root,
		msyncShow(root+"/ork", msyncBody(t, srcRows, srcRules)),
		msyncShow(p, msyncMissing),
		msyncInit(p),
		msyncDry(p, dryReply("rev1", true, "add r21", "add r22", "add r23")),
		msyncWriteRoute(p, refusal("state", "the matrix changed")),
	)
	if reason, err := rig.d.matrixSync(context.Background(), "p"); err == nil {
		t.Fatalf("sync with a failing apply: reason %q, no error", reason)
	}
	for _, rel := range matrixFiles {
		if _, err := os.Stat(filepath.Join(p, rel)); err == nil {
			t.Errorf("%s left behind by the failed sync", rel)
		}
	}
	if pr := rig.project(t); pr.MatrixDrifted {
		t.Error("the failed sync marked the project drifted")
	}
}

func TestMatrixSyncSkipsUnpinnedAndSource(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		setup        func(t *testing.T, rig *msyncRig)
	}{
		{"an unpinned project", "p", func(t *testing.T, rig *msyncRig) {
			rig.editP(t, func(pr *registry.Project) { pr.MatrixUnpinned = true })
		}},
		{"the project ork itself", "ork", func(t *testing.T, rig *msyncRig) {}},
		{"no project ork registered", "p", func(t *testing.T, rig *msyncRig) {
			rig.saveRegistry(t, func(f *registry.File) { f.Projects = f.Projects[:1] })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			routes := append([]clitest.Route{
				msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
				msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
			}, msyncAddR13(p)...)
			rig := newMsyncRig(t, root, routes...)
			tc.setup(t, rig)
			before := trackingGit(t, p, "rev-list", "--count", "HEAD")
			if reason, err := rig.d.matrixSync(context.Background(), tc.target); err != nil || reason != "" {
				t.Fatalf("sync: reason %q, error %v; want nothing to sync", reason, err)
			}
			for _, c := range rig.fake.CallsTo("slicer") {
				if slices.Contains(c.Args, "apply") {
					t.Errorf("slicer apply called: %v", c.Args)
				}
			}
			if after := trackingGit(t, p, "rev-list", "--count", "HEAD"); after != before {
				t.Errorf("commits %s, want %s", after, before)
			}
		})
	}
}

func TestMatrixSyncSkipsABusyOrUnfitCheckout(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, rig *msyncRig) (undo func())
	}{
		{"the spec lock held", func(t *testing.T, rig *msyncRig) func() {
			rig.d.runs.specMu.Lock()
			return rig.d.runs.specMu.Unlock
		}},
		{"the main lock held", func(t *testing.T, rig *msyncRig) func() {
			release, ok, err := engine.TryLockMainCheckout(context.Background(), engine.PlainGit(rig.d.runDeps(rig.project(t))), rig.p)
			if err != nil || !ok {
				t.Fatalf("lock: ok %v, error %v", ok, err)
			}
			return release
		}},
		{"a run of the project landing", func(t *testing.T, rig *msyncRig) func() {
			if _, err := rig.d.runs.deps.Store.Create(runrec.Record{ID: "relay-land", Project: "p", State: runrec.StateLand}); err != nil {
				t.Fatal(err)
			}
			return func() {}
		}},
		{"a checkout on another branch", func(t *testing.T, rig *msyncRig) func() {
			trackingGit(t, rig.p, "checkout", "-q", "-b", "other")
			return func() {}
		}},
		{"a merge in progress", func(t *testing.T, rig *msyncRig) func() {
			head := trackingGit(t, rig.p, "rev-parse", "HEAD")
			if err := os.WriteFile(filepath.Join(rig.p, ".git", "MERGE_HEAD"), []byte(head+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return func() {}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			routes := append([]clitest.Route{
				msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
				msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
			}, msyncAddR13(p)...)
			rig := newMsyncRig(t, root, routes...)
			mark := msyncMark(msyncTargetRows(), msyncTargetRules())
			rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = mark })
			defer tc.setup(t, rig)()
			reason, err := rig.d.matrixSync(context.Background(), "p")
			if err != nil || reason == "" {
				t.Fatalf("sync: reason %q, error %v; want a reason", reason, err)
			}
			if n := len(rig.writes(t)); n != 0 {
				t.Errorf("%d writes", n)
			}
			if pr := rig.project(t); pr.MatrixMark != mark || pr.MatrixDrifted {
				t.Errorf("mark %q drifted %v, want the stored mark and no drift", pr.MatrixMark, pr.MatrixDrifted)
			}
		})
	}
}

func TestMatrixPinAndUnpin(t *testing.T) {
	rig := newMsyncRig(t, t.TempDir())
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = "sha256:x"; pr.MatrixDrifted = true })
	request(t, rig.d, MethodMatrixSetPin, `{"project":"p","pinned":false}`)
	if pr := rig.project(t); !pr.MatrixUnpinned || pr.MatrixMark != "" || pr.MatrixDrifted {
		t.Fatalf("after unpin: %+v, want unpinned with no mark and no drift", pr)
	}
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = "sha256:y"; pr.MatrixDrifted = true })
	request(t, rig.d, MethodMatrixSetPin, `{"project":"p","pinned":true}`)
	if pr := rig.project(t); pr.MatrixUnpinned || pr.MatrixMark != "" || pr.MatrixDrifted {
		t.Fatalf("after pin: %+v, want pinned with no mark and no drift", pr)
	}
	for _, raw := range []string{`{"project":"ork","pinned":false}`, `{"project":"ork","pinned":true}`} {
		if _, err := rig.d.handle(context.Background(), MethodMatrixSetPin, json.RawMessage(raw)); ipc.ErrorOf(err).Code != CodeRefused {
			t.Errorf("%s: %v, want %s", raw, err, CodeRefused)
		}
	}
}

func TestMatrixResyncCommitsAnUncommittedEditFirst(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		// The preview reads p's matrix, the write reads it again, and the write's
		// own read after the apply sees the synced matrix.
		msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules()), msyncBody(t, msyncTargetRows(), msyncTargetRules()), msyncBody(t, msyncAfter(), msyncTargetRules())),
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = "sha256:edited"; pr.MatrixDrifted = true })
	trackingWrite(t, filepath.Join(p, ".slicer", "relay-roles.json"), "{\"hand\":true}\n")
	before := len(rig.commits(t))
	preview := request(t, rig.d, MethodMatrixResync, `{"project":"p","dry_run":true}`)
	var pv MatrixResyncResult
	if err := json.Unmarshal(preview, &pv); err != nil {
		t.Fatal(err)
	}
	if pv.Status != CopyWouldChange || pv.Digest == "" || len(pv.Uncommitted) != 1 {
		t.Fatalf("preview %+v, want a change with the edited matrix file", pv)
	}
	request(t, rig.d, MethodMatrixResync, fmt.Sprintf(`{"project":"p","expect":%q}`, pv.Digest))
	commits := rig.commits(t)
	if len(commits) != before+2 {
		t.Fatalf("commits %v, want two new ones", commits)
	}
	if commits[0] != engine.MatrixSyncSubject || commits[1] != "Tracking edits on main before matrix re-sync of p" {
		t.Errorf("commits %v, want the edit first and then the sync", commits[:2])
	}
	if pr := rig.project(t); pr.MatrixDrifted || pr.MatrixMark != msyncMark(msyncAfter(), msyncTargetRules()) {
		t.Errorf("after resync: %+v, want drift cleared and the mark stored", pr)
	}
}

func TestMatrixResyncRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		setup     func(t *testing.T, rig *msyncRig)
	}{
		{name: "an unpinned project", raw: `{"project":"p","dry_run":true}`,
			setup: func(t *testing.T, rig *msyncRig) {
				rig.editP(t, func(pr *registry.Project) { pr.MatrixUnpinned = true })
			}},
		{name: "the project ork", raw: `{"project":"ork","dry_run":true}`},
		{name: "a busy checkout", raw: `{"project":"p","dry_run":true}`,
			setup: func(t *testing.T, rig *msyncRig) { trackingGit(t, rig.p, "checkout", "-q", "-b", "other") }},
		{name: "a stale preview", raw: `{"project":"p","expect":"sha256:stale"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			p := root + "/p"
			routes := append([]clitest.Route{
				msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
				msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
			}, msyncAddR13(p)...)
			rig := newMsyncRig(t, root, routes...)
			if tc.setup != nil {
				tc.setup(t, rig)
			}
			before := len(rig.commits(t))
			_, err := rig.d.handle(context.Background(), MethodMatrixResync, json.RawMessage(tc.raw))
			want := CodeRefused
			if tc.name == "a stale preview" {
				want = CodeStalePreview
			}
			if e := ipc.ErrorOf(err); err == nil || e.Code != want {
				t.Fatalf("error %v, want code %s", err, want)
			}
			if n := len(rig.writes(t)); n != 0 {
				t.Errorf("%d writes", n)
			}
			if after := len(rig.commits(t)); after != before {
				t.Errorf("commits changed from %d to %d", before, after)
			}
		})
	}
}

// TestMatrixSyncRefusesARuleNamingTakenAndKeptCheckRows: a sync takes ork's spec
// check row but keeps the target's own UI pass row, so ork's rule that names both
// cannot be copied whole. The sync refuses it, rather than drop the rule.
func TestMatrixSyncRefusesARuleNamingTakenAndKeptCheckRows(t *testing.T) {
	source := &slicercli.Matrix{
		Rows:  []slicercli.Row{cRow("r1", "implementer", "Codex", "gpt-x"), cRow("r3", "reviewer", "Claude Code", "opus"), cRow("r14", "reviewer", "Claude Code", "ui")},
		Rules: []slicercli.Rule{{ID: "u11", Text: "The spec check runs the Spec check row (r3), and the UI pass runs the UI pass row (r14)."}},
	}
	target := &slicercli.Matrix{
		Rows:  []slicercli.Row{cRow("r21", "implementer", "Codex", "own"), cRow("r24", "reviewer", "Codex", "own-ui")},
		Rules: []slicercli.Rule{{ID: "u9", Text: "The UI pass runs the UI pass row (r24)."}},
	}
	_, err := planMatrix(registry.Project{Name: matrixSource}, source, registry.Project{Name: "p"}, target, true)
	if err == nil || ipc.ErrorOf(err).Code != CodeCopyConflict {
		t.Fatalf("plan error %v, want %s: the rule must not be dropped silently", err, CodeCopyConflict)
	}
}

// TestMatrixSyncPlanOfASyncedMatrixChangesNothing: after a sync, a second plan
// over the synced matrix changes nothing. ork's fallback spec check row r5 is
// listed by its settings and named by no rule, so no sync copies it, and a second
// sync does not remove it.
func TestMatrixSyncPlanOfASyncedMatrixChangesNothing(t *testing.T) {
	ork := registry.Project{Name: matrixSource, SpecCheckRows: []string{"r5"}}
	p := registry.Project{Name: "p"}
	source := &slicercli.Matrix{
		Rows:  []slicercli.Row{cRow("r1", "implementer", "Codex", "gpt-x"), cRow("r3", "reviewer", "Claude Code", "opus"), cRow("r5", "reviewer", "Codex", "fallback")},
		Rules: []slicercli.Rule{{ID: "u1", Text: "The spec check runs the Spec check row (r3)."}},
	}
	target := &slicercli.Matrix{Rows: []slicercli.Row{cRow("t1", "implementer", "Codex", "own")}}
	first, err := planMatrix(ork, source, p, target, true)
	if err != nil {
		t.Fatal(err)
	}
	// slicer gives each row it adds an id, and the rules are written with those ids.
	added := map[string]string{}
	for i, from := range first.newRows() {
		added[from] = fmt.Sprintf("r%d", 100+i)
	}
	if err := first.rewrite(added); err != nil {
		t.Fatal(err)
	}
	synced := &slicercli.Matrix{}
	for _, r := range first.rows {
		row := r.row
		row.ID = r.id
		if row.ID == "" {
			row.ID = added[r.from]
		}
		synced.Rows = append(synced.Rows, row)
	}
	for i, r := range first.rules {
		id := r.id
		if id == "" {
			id = fmt.Sprintf("u%d", i+1)
		}
		synced.Rules = append(synced.Rules, slicercli.Rule{ID: id, Text: r.text})
	}
	second, err := planMatrix(ork, source, p, synced, true)
	if err != nil {
		t.Fatal(err)
	}
	if second.pending() || len(second.rows) != len(synced.Rows) || len(second.rules) != len(synced.Rules) {
		t.Fatalf("second plan has %d rows and %d rules, want the synced matrix's %d and %d", len(second.rows), len(second.rules), len(synced.Rows), len(synced.Rules))
	}
	for i, r := range second.rows {
		if r.id != synced.Rows[i].ID || !sameRow(r.row, synced.Rows[i]) {
			t.Errorf("second plan row %d is %+v, want the synced row %+v", i, r, synced.Rows[i])
		}
	}
	for i, r := range second.rules {
		if r.id != synced.Rules[i].ID || r.text != synced.Rules[i].Text {
			t.Errorf("second plan rule %d is %+v, want the synced rule %+v", i, r, synced.Rules[i])
		}
	}
}

// TestMatrixResyncOfAMatchingMatrixClearsDrift: a drifted project whose matrix
// already matches ork's previews as unchanged with a digest, and the write bound to
// that digest stores the mark and clears the drift without writing a matrix.
func TestMatrixResyncOfAMatchingMatrixClearsDrift(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	rig := newMsyncRig(t, root,
		msyncShow(root+"/ork", msyncBody(t, srcRows, srcRules)),
		msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
		msyncDry(p, dryReply("rev1", false)),
	)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = "sha256:edited"; pr.MatrixDrifted = true })
	var preview MatrixResyncResult
	if err := json.Unmarshal(request(t, rig.d, MethodMatrixResync, `{"project":"p","dry_run":true}`), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Status != CopyUnchanged || preview.Digest == "" {
		t.Fatalf("preview %+v, want unchanged with a digest", preview)
	}
	request(t, rig.d, MethodMatrixResync, fmt.Sprintf(`{"project":"p","expect":%q}`, preview.Digest))
	if n := len(rig.writes(t)); n != 0 {
		t.Errorf("%d writes for a matrix that matches ork's", n)
	}
	if pr := rig.project(t); pr.MatrixDrifted || pr.MatrixMark != msyncMark(msyncTargetRows(), msyncTargetRules()) {
		t.Errorf("after resync: mark %q drifted %v, want the matrix's mark and no drift", pr.MatrixMark, pr.MatrixDrifted)
	}
}

// msyncRecommend is the lineup slicer recommends for the item of a sync test.
var msyncRecommend = clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true,
	Stdout: `{"roles":[{"role":"implementer","row":{"agent":"Claude Code","model":"sonnet","reasoning":"high"}},{"role":"reviewer","row":{"id":"r5","agent":"Claude Code","model":"opus","reasoning":"medium"}}]}`}

// TestRunStartProceedsWhenTheMatrixSyncIsSkipped: a spec check that holds the spec
// lock skips the sync. run.plan carries the reason, and run.start with that plan
// still starts and writes nothing; its reply message carries the reason too.
func TestRunStartProceedsWhenTheMatrixSyncIsSkipped(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules())),
		msyncRecommend,
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = msyncMark(msyncTargetRows(), msyncTargetRules()) })
	// The lock is held through both calls: run.start does not take it, and each
	// call's sync finds it held and gives the reason.
	rig.d.runs.specMu.Lock()
	defer rig.d.runs.specMu.Unlock()
	planBytes := request(t, rig.d, "run.plan", `{"project":"p","item":"s455"}`)
	var plan RunPlan
	if err := json.Unmarshal(planBytes, &plan); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.MatrixNote, "spec lock") {
		t.Fatalf("plan matrix note %q, want the spec lock as the reason", plan.MatrixNote)
	}
	var got RunReply
	if err := json.Unmarshal(request(t, rig.d, MethodRunStart, `{"project":"p","item":"s455","expected":`+string(planBytes)+`}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.ID == "" {
		t.Fatal("run.start did not start")
	}
	if !strings.Contains(got.Message, "role matrix: a spec check") {
		t.Errorf("reply message %q, want the spec lock as the matrix note", got.Message)
	}
	if n := len(rig.writes(t)); n != 0 {
		t.Errorf("%d writes while the spec lock was held", n)
	}
}

// TestWaveStartSyncsTheMatrixBeforePlanning: a wave syncs the matrix once, before
// its first member is planned, so the write comes before the lineup is recommended.
func TestWaveStartSyncsTheMatrixBeforePlanning(t *testing.T) {
	root := t.TempDir()
	p := root + "/p"
	routes := append([]clitest.Route{
		msyncShow(root+"/ork", msyncBody(t, msyncSourceNew(), srcRules)),
		msyncShow(p, msyncBody(t, msyncTargetRows(), msyncTargetRules()), msyncBody(t, msyncAfter(), msyncTargetRules())),
		msyncRecommend,
	}, msyncAddR13(p)...)
	rig := newMsyncRig(t, root, routes...)
	rig.editP(t, func(pr *registry.Project) { pr.MatrixMark = msyncMark(msyncTargetRows(), msyncTargetRules()) })
	if _, err := rig.d.startWave(context.Background(), WaveStartParams{Items: []RunParams{{Project: "p", Item: "s455"}}}); err != nil {
		t.Fatal(err)
	}
	write, recommend := -1, -1
	for i, c := range rig.fake.Calls() {
		if write < 0 && slices.Contains(c.Args, "apply") && !slices.Contains(c.Args, "--dry-run") {
			write = i
		}
		if recommend < 0 && slices.Contains(c.Args, "recommend") {
			recommend = i
		}
	}
	if write < 0 || recommend < 0 {
		t.Fatalf("write call %d, recommend call %d; want both", write, recommend)
	}
	if write > recommend {
		t.Errorf("the lineup was recommended (call %d) before the matrix was written (call %d)", recommend, write)
	}
}

// msyncAutoRig is the autopilot fixture of the sync tests: p, which is on, and
// b, which is off, both git repositories on main, and ork at the path ork with
// nothing in it. It returns the daemon and b's path. routes go before the defaults.
func msyncAutoRig(t *testing.T, ork string, routes ...clitest.Route) (*Daemon, string) {
	t.Helper()
	bPath := filepath.Join(t.TempDir(), "b")
	d, _ := trackingDaemonWith(t, append(routes, autoQuietRefill()...)...)
	autoSecondRepo(t, bPath)
	autoEdit(t, d, func(f *registry.File) {
		a := f.Projects[0]
		a.Auto = true
		b := a
		b.Name, b.Path, b.Auto = "b", bPath, false
		f.Projects = []registry.Project{a, b, {Name: "ork", Path: ork}}
	})
	return d, bPath
}

// TestAutoPassSyncsTheMatrixOfEachProjectItRuns: a pass syncs the matrix of the
// project it runs and not of one that is off. A failed read of ork is the error
// of the project being synced, since ork is read first.
func TestAutoPassSyncsTheMatrixOfEachProjectItRuns(t *testing.T) {
	t.Run("a failed read of ork is the error of p", func(t *testing.T) {
		failing := clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show", "--json", "--root", clitest.AnyArg}, Exit: 1, Stdout: `{"error":{"code":"broke","message":"matrix broke"}}`}
		d, _ := msyncAutoRig(t, filepath.Join(t.TempDir(), "ork"), failing)
		d.autoPass(context.Background())
		errs := map[string]string{}
		for _, proj := range autoReport(t, d).Projects {
			errs[proj.Name] = proj.Error
		}
		if !strings.Contains(errs["p"], "matrix broke") {
			t.Errorf("project p error %q, want the failed matrix read", errs["p"])
		}
		if errs["b"] != "" {
			t.Errorf("project b error %q, want none: it is off, so it is not synced", errs["b"])
		}
	})
	t.Run("p is synced and b is not", func(t *testing.T) {
		ork := filepath.Join(t.TempDir(), "ork")
		d, bPath := msyncAutoRig(t, ork,
			msyncShow(ork, msyncBody(t, msyncSourceNew(), srcRules)),
			// p's matrix is read before the dry run and again after the write.
			msyncShow(clitest.AnyArg, msyncBody(t, msyncTargetRows(), msyncTargetRules()), msyncBody(t, msyncAfter(), msyncTargetRules())),
			msyncDry(clitest.AnyArg, dryReply("rev1", true, "add r13")),
			msyncWriteRoute(clitest.AnyArg, dryReply("rev1", true, "add r13")),
		)
		autoEdit(t, d, func(f *registry.File) { f.Projects[0].MatrixMark = msyncMark(msyncTargetRows(), msyncTargetRules()) })
		d.autoPass(context.Background())
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		if pr, _ := find(f, "p"); pr.MatrixMark != msyncMark(msyncAfter(), msyncTargetRules()) {
			t.Errorf("p's mark %q, want the mark of the synced matrix", pr.MatrixMark)
		}
		wrote := false
		for _, c := range lastFake.Calls() {
			if slices.Contains(c.Args, "apply") && !slices.Contains(c.Args, "--dry-run") {
				wrote = true
			}
			if slices.Contains(c.Args, "relay-roles") && slices.Contains(c.Args, bPath) {
				t.Errorf("a role matrix call for b, which is off: %v", c.Args)
			}
		}
		if !wrote {
			t.Error("p's matrix was not written")
		}
	})
}

// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestScopeWarningsNamesPathsOutsideTheList(t *testing.T) {
	changed := []string{"internal/engine/check.go", "CHANGELOG.md", "docs/design.md", "docs/design.md.bak", "CHANGELOG.md"}
	want := []string{"CHANGELOG.md", "docs/design.md.bak"}
	for _, allowed := range [][]string{{"internal/engine", "docs/design.md"}, {"internal/engine/", "docs/design.md"}} {
		if got := ScopeWarnings(changed, allowed); !reflect.DeepEqual(got, want) {
			t.Fatalf("warnings %v, want %v", got, want)
		}
	}
}

func TestScopeWarningsNoneWhenEveryPathIsListed(t *testing.T) {
	if got := ScopeWarnings([]string{"internal/engine", "internal/engine/check.go", "docs/design.md"}, []string{"internal/engine", "docs/design.md"}); len(got) != 0 {
		t.Fatalf("warnings %v", got)
	}
}

func TestScopeWarningsTrackingFilesAreNeverOutOfScope(t *testing.T) {
	if got := ScopeWarnings([]string{".slicer/index.json", ".slicer/render/ROADMAP.md"}, []string{"internal/engine"}); len(got) != 0 {
		t.Fatalf("warnings %v", got)
	}
}

func TestScopeWarningsNeedsAList(t *testing.T) {
	if got := ScopeWarnings([]string{"CHANGELOG.md"}, nil); len(got) != 0 {
		t.Fatalf("warnings %v", got)
	}
}

func TestFilesScopeReadsOnlyChangedPaths(t *testing.T) {
	out := " M modified\x00A  added\x00 D deleted\x00?? untracked file\x00R  new name\x00old name\x00 C copy new\x00copy old\x00!! ignored\x00"
	want := []string{"modified", "added", "deleted", "untracked file", "new name", "old name", "copy new", "copy old"}
	if got := parsePorcelainZ(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths %q, want %q", got, want)
	}
}

// S398 (S50 item 1): -z output is unquoted, and a worktree-column rename keeps both paths.
func TestFilesScopeReadsQuotedAndWorktreeRenamedPaths(t *testing.T) {
	out := " M a\"b.go\x00 R new.go\x00old.go\x00"
	want := []string{"a\"b.go", "new.go", "old.go"}
	if got := parsePorcelainZ(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths %q, want %q", got, want)
	}
}

func TestScopeWarningsSiblingDirectoryIsOutside(t *testing.T) {
	got := ScopeWarnings([]string{"internal/engine2/x.go", "internal/engine/x.go"}, []string{"internal/engine"})
	if want := []string{"internal/engine2/x.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("warnings %v, want %v", got, want)
	}
}

// config, when given, is what `slicer config --json` prints in the worktree.
func filesScopeHarness(t *testing.T, paths []string, status string, failure string, config ...string) *harness {
	t.Helper()
	return filesScopeHarnessWith(t, paths, status, failure, nil, config...)
}

// filesScopeHarnessWith is filesScopeHarness with extra routes, answered after the scope routes.
// extra is a func because the routes name the project and worktree paths.
func filesScopeHarnessWith(t *testing.T, paths []string, status string, failure string, extra func(P, W string) []clitest.Route, config ...string) *harness {
	t.Helper()
	rawPaths, _ := json.Marshal(paths)
	raw := strings.TrimSuffix(sliceJSON(), "}") + ",\"paths\":" + string(rawPaths) + "}"
	return newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			show := clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw}
			// Implementer, reviewer and slice checks read the spec first, and each round
			// reads it twice: the Files resync (S1816), then its own read. The round
			// check reads it once more (S1558). The seventh read is the advisory
			// scope check. The gate's own spec read must still succeed.
			if failure == "show" || failure == "decode" {
				bad := clitest.Reply{Exit: 1, Stderr: "show unavailable"}
				if failure == "decode" {
					bad = clitest.Reply{Stdout: "{"}
				}
				show.Seq = []clitest.Reply{{Stdout: raw}, {Stdout: raw}, {Stdout: raw}, {Stdout: raw}, {Stdout: raw}, {Stdout: raw}, bad, {Stdout: raw}}
			}
			git := clitest.Route{Tool: "git", Args: []string{"-C", W, "status", "--porcelain=v1", "-z", "--untracked-files=all"}, Stdout: status}
			if failure == "git" {
				git.Exit = 1
				git.Stderr = "status unavailable"
			}
			routes := []clitest.Route{show, git}
			// A subfolder project reads slicer in its folder of the worktree (S2076).
			cd := subfolderOf(W)
			routes = append(routes,
				clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", cd}, Stdout: raw},
				clitest.Route{Tool: "slicer", Args: []string{"check", "--json", "--root", cd}, Stdout: `{"ok":true,"stale_render":[],"stale_sync":[],"problems":[],"warnings":[]}`},
			)
			if len(config) == 0 {
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"config", "--json", "--root", cd}, Stdout: `{"changelog_path":"","changelog_entries_dir":"landed-changed"}`})
			}
			if extra != nil {
				routes = append(routes, extra(P, W)...)
			}
			for _, c := range config {
				routes = append(routes, existingWorktreeRoutes(P, W)...)
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"config", "--json", "--root", W}, Stdout: c})
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"config", "--json", "--root", cd}, Stdout: c})
			}
			return routes
		}
	})
}

func scopeGateBrief(t *testing.T, h *harness) (string, runrec.Record) {
	t.Helper()
	e := h.start()
	rec := e.run.Snapshot()
	for _, req := range h.runner.requests() {
		if req.Role == RoleGate {
			return req.Brief, rec
		}
	}
	t.Fatalf("gate did not run: state %s, pending %+v", rec.State, rec.Pending)
	return "", rec
}

func TestGateBriefListsTheOutOfScopeFiles(t *testing.T) {
	h := filesScopeHarness(t, []string{"internal/engine"}, " M CHANGELOG.md\x00 M internal/engine/check.go\x00 M .slicer/index.json\x00", "")
	brief, _ := scopeGateBrief(t, h)
	_, body, ok := strings.Cut(brief, "## Out of scope files\n\n")
	if !ok {
		t.Fatal("no Out of scope files section")
	}
	for _, want := range []string{"CHANGELOG.md", "warning", "Files list", "adj 119", "gate", "does not fail the gate"} {
		if !strings.Contains(body, want) {
			t.Errorf("scope section lacks %q: %s", want, body)
		}
	}
	if strings.Contains(body, "internal/engine/check.go") || strings.Contains(body, ".slicer/index.json") {
		t.Fatal("scope section names covered or tracking files")
	}
}

// S332: the item's own changelog entry is part of the slice, whatever the Files list says.
func TestGateBriefDoesNotFlagTheItemsChangelogEntry(t *testing.T) {
	h := filesScopeHarness(t, []string{"internal/engine"}, " M internal/engine/check.go\x00?? landed-changed/S04.md\x00?? landed-changed/S05.md\x00", "", entryFolderOn)
	writeFile(t, filepath.Join(h.W, "landed-changed", "S04.md"), "entry text\n")
	brief, _ := scopeGateBrief(t, h)
	_, body, ok := strings.Cut(brief, "## Out of scope files\n\n")
	if !ok {
		t.Fatal("no Out of scope files section")
	}
	if !strings.Contains(body, "landed-changed/S05.md") {
		t.Errorf("scope section lacks the other item's entry: %s", body)
	}
	if strings.Contains(body, "landed-changed/S04.md") {
		t.Errorf("scope section flags the item's own entry: %s", body)
	}
}

func TestGateBriefHasNoScopeSectionWhenEveryFileIsListed(t *testing.T) {
	for _, paths := range [][]string{{"internal/engine", "CHANGELOG.md"}, nil} {
		t.Run(strings.Join(paths, ","), func(t *testing.T) {
			h := filesScopeHarness(t, paths, " M CHANGELOG.md\x00 M internal/engine/check.go\x00", "")
			brief, _ := scopeGateBrief(t, h)
			if strings.Contains(brief, "## Out of scope files") {
				t.Fatal("unexpected scope section")
			}
			if len(paths) == 0 && len(h.calls("git", "-C", h.W, "status", "--porcelain=v1")) != 0 {
				t.Fatal("status read without a Files list")
			}
		})
	}
}

func TestFilesScopeNeverStopsOrPausesARun(t *testing.T) {
	var baseline runrec.Record
	for _, tc := range []struct{ name, status, failure string }{
		{"listed", " M internal/engine/check.go\x00", ""},
		{"unlisted", " M CHANGELOG.md\x00", ""},
		{"show fails", " M CHANGELOG.md\x00", "show"},
		{"show malformed", " M CHANGELOG.md\x00", "decode"},
		{"git fails", " M CHANGELOG.md\x00", "git"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := filesScopeHarness(t, []string{"internal/engine"}, tc.status, tc.failure)
			brief, rec := scopeGateBrief(t, h)
			if tc.name == "listed" {
				baseline = rec
			}
			if rec.State != runrec.StateAwaitingApproval || rec.State != baseline.State || !reflect.DeepEqual(rec.Pending, baseline.Pending) {
				t.Fatalf("scope changed state or pending: %s %+v", rec.State, rec.Pending)
			}
			if tc.failure != "" && strings.Contains(brief, "## Out of scope files") {
				t.Fatal("failed read adds scope section")
			}
		})
	}
}

// baseReads routes the S696 comparison for one path: the blob id at the tip of
// main (rev, exiting revExit) and the worktree file's blob id (hash, exiting hashExit).
func baseReads(W, path, rev string, revExit int, hash string, hashExit int) []clitest.Route {
	return []clitest.Route{
		{Tool: "git", Args: []string{"-C", W, "rev-parse", "--verify", "-q", "main:" + path}, Stdout: rev + "\n", Exit: revExit},
		{Tool: "git", Args: []string{"-C", W, "hash-object", "--", path}, Stdout: hash + "\n", Exit: hashExit},
	}
}

// scopeBody returns the text under "## Out of scope files" in the gate brief.
func scopeBody(t *testing.T, brief string) string {
	t.Helper()
	_, body, ok := strings.Cut(brief, "## Out of scope files\n\n")
	if !ok {
		t.Fatal("no Out of scope files section")
	}
	return body
}

const scopeStatus = "A  decisions/0406-a.md\x00A  decisions/0407-b.md\x00 M CHANGELOG.md\x00"

// S696: a listed file whose content equals the tip of main is marked, and stays listed.
func TestGateBriefNotesFilesIdenticalToMain(t *testing.T) {
	h := filesScopeHarnessWith(t, []string{"internal/engine"}, scopeStatus, "", func(P, W string) []clitest.Route {
		routes := []clitest.Route{{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"}}
		routes = append(routes, baseReads(W, "decisions/0406-a.md", "aaa", 0, "aaa", 0)...)
		routes = append(routes, baseReads(W, "decisions/0407-b.md", "bbb", 0, "ccc", 0)...)
		routes = append(routes, clitest.Route{Tool: "git", Args: []string{"-C", W, "rev-parse", "--verify", "-q", "main:CHANGELOG.md"}, Exit: 1})
		return routes
	})
	brief, _ := scopeGateBrief(t, h)
	body := scopeBody(t, brief)
	lines := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		if rest, ok := strings.CutPrefix(line, "- "); ok {
			path, _, _ := strings.Cut(rest, " ")
			lines[path] = rest
		}
	}
	for _, path := range []string{"decisions/0406-a.md", "decisions/0407-b.md", "CHANGELOG.md"} {
		if _, ok := lines[path]; !ok {
			t.Errorf("scope section lacks %s: %s", path, body)
		}
	}
	if got, want := lines["decisions/0406-a.md"], "decisions/0406-a.md (identical to main)"; got != want {
		t.Errorf("0406 line %q, want %q", got, want)
	}
	for _, path := range []string{"decisions/0407-b.md", "CHANGELOG.md"} {
		if strings.Contains(lines[path], "identical") {
			t.Errorf("%s marked identical: %q", path, lines[path])
		}
	}
	if n := strings.Count(body, "(identical to main)"); n != 1 {
		t.Errorf("%d marks, want 1: %s", n, body)
	}
	for _, want := range []string{"warning", "does not fail the gate", "A path marked identical has the same content as the tip of main."} {
		if !strings.Contains(body, want) {
			t.Errorf("scope section lacks %q: %s", want, body)
		}
	}
}

func TestGateBriefScopeListStaysPlainWhenMainReadFails(t *testing.T) {
	baselineHarness := filesScopeHarness(t, []string{"internal/engine"}, " M internal/engine/check.go\x00", "")
	_, baseline := scopeGateBrief(t, baselineHarness)
	paths := []string{"decisions/0406-a.md", "decisions/0407-b.md", "CHANGELOG.md"}
	for _, tc := range []struct {
		name   string
		routes func(P, W string) []clitest.Route
	}{
		{"every read exits 1", func(P, W string) []clitest.Route {
			var routes []clitest.Route
			for _, path := range paths {
				routes = append(routes, baseReads(W, path, "aaa", 1, "aaa", 1)...)
			}
			return routes
		}},
		{"the base branch read fails", func(P, W string) []clitest.Route {
			// The blob reads would match, so only the failed base read keeps the lines plain.
			routes := []clitest.Route{{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n", Exit: 128, Stderr: "fatal: ref HEAD is not a symbolic ref"}}
			for _, path := range paths {
				routes = append(routes, baseReads(W, path, "aaa", 0, "aaa", 0)...)
			}
			return routes
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := filesScopeHarnessWith(t, []string{"internal/engine"}, scopeStatus, "", tc.routes)
			brief, rec := scopeGateBrief(t, h)
			body := scopeBody(t, brief)
			for _, path := range paths {
				if !strings.Contains(body, "- "+path+"\n") {
					t.Errorf("scope section lacks the plain line for %s: %s", path, body)
				}
			}
			if strings.Contains(body, "identical") {
				t.Errorf("scope section marks a file identical: %s", body)
			}
			if rec.State != runrec.StateAwaitingApproval || !reflect.DeepEqual(rec.Pending, baseline.Pending) {
				t.Fatalf("scope changed state or pending: %s %+v", rec.State, rec.Pending)
			}
		})
	}
}

func TestGateBriefDoesNotMarkADeletedFileIdentical(t *testing.T) {
	h := filesScopeHarnessWith(t, []string{"internal/engine"}, " D decisions/0406-a.md\x00", "", func(P, W string) []clitest.Route {
		return append([]clitest.Route{{Tool: "git", Args: []string{"-C", P, "symbolic-ref", "--short", "HEAD"}, Stdout: "main\n"}},
			baseReads(W, "decisions/0406-a.md", "aaa", 0, "aaa", 128)...)
	})
	brief, _ := scopeGateBrief(t, h)
	body := scopeBody(t, brief)
	if !strings.Contains(body, "- decisions/0406-a.md\n") {
		t.Errorf("scope section lacks the plain line: %s", body)
	}
	if strings.Contains(body, "identical") {
		t.Errorf("deleted file marked identical: %s", body)
	}
}

// S1643: git status paths are relative to the repository root, and the Files list is
// relative to the project, which is the libraries/p folder of the repository here.
func TestGateBriefScopeResolvesProjectPrefix(t *testing.T) {
	h := filesScopeHarnessWith(t, []string{"src/a.cs"}, " M libraries/p/src/a.cs\x00 M libraries/p/src/b.cs\x00", "", func(P, W string) []clitest.Route {
		return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "libraries/p/\n"}}
	})
	// The check directory is the project folder in the worktree, which a real checkout has.
	h.deps.GitBin = worktreeAddMakesFolder(t, h.deps.GitBin) // the worktree add checks the project folder out (S2076)
	brief, _ := scopeGateBrief(t, h)
	body := scopeBody(t, brief)
	if strings.Contains(body, "libraries/p/src/a.cs") {
		t.Errorf("scope section names a listed file: %s", body)
	}
	if !strings.Contains(body, "- libraries/p/src/b.cs") {
		t.Errorf("scope section lacks the unlisted file: %s", body)
	}
}

// S1643: a failed prefix read leaves the Files list as it is, so the file is still reported.
func TestScopeSectionKeepsTheListWhenPrefixReadFails(t *testing.T) {
	ok := clitest.Reply{Stdout: "libraries/p/\n"}
	bad := clitest.Reply{Exit: 128, Stderr: "fatal: not a git repository\n"}
	h := filesScopeHarnessWith(t, []string{"src/a.cs"}, " M libraries/p/src/a.cs\x00", "", func(P, W string) []clitest.Route {
		// scopeSection reads the project folder (slicerRoot), then the changelog entry's
		// folder (changelogEntry, S332), then the prefix that maps the Files list to the
		// repository (projectPrefixWith). Only the third read fails.
		return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Seq: []clitest.Reply{ok, ok, bad, ok}}}
	})
	// The worktree exists already, so no worktree add runs: the project folder is made here (S2076).
	writeFile(t, filepath.Join(subfolderOf(h.W), "README.md"), "p\n")
	e := &Engine{d: h.deps, proj: registry.Project{Path: h.P}}
	section := e.scopeSection(context.Background(), runrec.Record{Item: item, Worktree: h.W})
	if section == nil || !strings.Contains(section.Body, "- libraries/p/src/a.cs") {
		t.Errorf("scope section lacks the file after a failed prefix read: %+v", section)
	}
}

// S1975: the project's own .slicer folder under its subfolder prefix is exempt,
// other unlisted paths including another project's .slicer folder still report.
func TestScopeSectionExemptsProjectTrackingFiles(t *testing.T) {
	t.Run("own tracking files exempt", func(t *testing.T) {
		h := filesScopeHarnessWith(t, []string{"src/a.cs"}, " M libraries/p/src/a.cs\x00 M libraries/p/.slicer/index.json\x00 M libraries/p/.slicer/render/ROADMAP.md\x00 M .slicer/index.json\x00", "", func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "libraries/p/\n"}}
		})
		writeFile(t, filepath.Join(subfolderOf(h.W), "README.md"), "p\n")
		e := &Engine{d: h.deps, proj: registry.Project{Path: h.P}}
		if section := e.scopeSection(context.Background(), runrec.Record{Item: item, Worktree: h.W}); section != nil {
			t.Errorf("scope section reports exempt files: %+v", section)
		}
	})
	t.Run("other unlisted paths still report", func(t *testing.T) {
		h := filesScopeHarnessWith(t, []string{"src/a.cs"}, " M libraries/p/.slicer/index.json\x00 M libraries/p/src/b.cs\x00 M libraries/p/.slicer-notes/x.md\x00 M libraries/q/.slicer/index.json\x00", "", func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "libraries/p/\n"}}
		})
		writeFile(t, filepath.Join(subfolderOf(h.W), "README.md"), "p\n")
		e := &Engine{d: h.deps, proj: registry.Project{Path: h.P}}
		section := e.scopeSection(context.Background(), runrec.Record{Item: item, Worktree: h.W})
		if section == nil {
			t.Fatal("scope section is nil")
		}
		body := strings.SplitN(section.Body, "\n\n", 2)[0]
		want := "- libraries/p/.slicer-notes/x.md\n- libraries/p/src/b.cs\n- libraries/q/.slicer/index.json"
		if body != want {
			t.Errorf("scope section body = %q, want %q", body, want)
		}
	})
}

// S1643: the item's changelog entry is project-relative, so the prefix applies to it too.
func TestGateBriefScopeResolvesProjectPrefixForTheChangelogEntry(t *testing.T) {
	h := filesScopeHarnessWith(t, []string{"src/a.cs"}, " M libraries/p/src/a.cs\x00?? libraries/p/landed-changed/S04.md\x00?? libraries/p/landed-changed/S05.md\x00", "", func(P, W string) []clitest.Route {
		return []clitest.Route{{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}, Stdout: "libraries/p/\n"}}
	}, entryFolderOn)
	// The gate's existence check reads the entry from the worktree root (states.go), so the file goes there.
	writeFile(t, filepath.Join(h.W, "landed-changed", "S04.md"), "entry text\n")
	// The worktree exists already, so no worktree add runs: the project folder is made here (S2076).
	writeFile(t, filepath.Join(subfolderOf(h.W), "README.md"), "p\n")
	brief, _ := scopeGateBrief(t, h)
	body := scopeBody(t, brief)
	if strings.Contains(body, "libraries/p/landed-changed/S04.md") {
		t.Errorf("scope section flags the item's own entry: %s", body)
	}
	if !strings.Contains(body, "- libraries/p/landed-changed/S05.md") {
		t.Errorf("scope section lacks the other item's entry: %s", body)
	}
}

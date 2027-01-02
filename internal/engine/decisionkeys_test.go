// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func decisionDiff(path, lines string) string {
	return "diff --git a/" + path + " b/" + path + "\n--- a/" + path + "\n+++ b/" + path + "\n@@ -1 +1 @@\n" + lines
}

func TestDiffCitedKeys(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"phrases", "+owner 2026-11-27 `z.last`\n+adj 12 [a.first]\n+adj (b.middle)\n+adj a.first\n", []string{"a.first", "b.middle", "z.last"}},
		{"decorations", "+(adj 12, `a.first`)\n+[adj b.middle]\n+owner 2026-11-27: (z.last)\n", []string{"a.first", "b.middle", "z.last"}},
		{"not citations", "+plain `a.first`\n-adj b.middle\n adj c.context\n+adjective d.nope\n+adjacent.key\n", nil},
		{"headers", "", nil},
		{"uppercase filename", "+adj README.md\n", nil},
		{"uppercase key", "+Adj Foo.Bar\n", nil},
		{"uppercase phrase", "+Adj a.key\n", []string{"a.key"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "docs/x.md"
			if tc.name == "headers" {
				path = "docs/adj a.header"
			}
			if got := diffCitedKeys(decisionDiff(path, tc.text)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("keys = %v, want %v", got, tc.want)
			}
		})
	}
	for _, path := range []string{".slicer/x.md", "decisions/x.md", "landed-changed/S537.md", "internal/engine/x_test.go", "y_test.go"} {
		t.Run(path, func(t *testing.T) {
			if got := diffCitedKeys(decisionDiff(path, "+adj a.first\n")); len(got) != 0 {
				t.Fatalf("excluded path keys = %v", got)
			}
		})
	}
	for _, path := range []string{"internal/engine/x.go", "docs/x_test.md", "x_test.go.txt"} {
		t.Run("kept "+path, func(t *testing.T) {
			if got := diffCitedKeys(decisionDiff(path, "+adj a.first\n")); !reflect.DeepEqual(got, []string{"a.first"}) {
				t.Fatalf("kept path keys = %v", got)
			}
		})
	}
}

func TestSpecOpenLines(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"`a.key` is open", []string{"a.key"}}, {"[a.key] is undecided", []string{"a.key"}},
		{"not decided: `a.key`", []string{"a.key"}}, {"`a.key` is OPEN", []string{"a.key"}},
		{"`a.key` is reopened", nil}, {"`a.key` decided", nil}, {"open without key", nil},
		{"`a.key`\nopen", nil},
		{"`a.spec-open-key` is decided", nil},
		{"[a.undecided-key] is decided", nil},
		{"Apply `review.spec-open-key` and `review.decision-key-citation`.", nil},
		{"`a.spec-open-key` is open", []string{"a.spec-open-key"}},
	} {
		t.Run(tc.line, func(t *testing.T) {
			if got := specOpenLines(tc.line); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("open keys = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProposedUntilDecidedLines(t *testing.T) {
	example := "Mark both *proposed* until adj records the decision (`draft.taken-key`)"
	two := "Keep proposed until [b.second-key] and (`a.first-key`) are decided, also [b.second-key]"
	second := "Keep proposed until (`z.only-key`) is decided"
	bracket := "Keep this proposed until [draft.taken-key] is decided"
	for _, tc := range []struct {
		name, body string
		texts      []string
		keys       [][]string
	}{
		{"asterisks and decision", example, []string{example}, [][]string{{"draft.taken-key"}}},
		{"decided and brackets", bracket, []string{bracket}, [][]string{{"draft.taken-key"}}},
		{"two keys sorted unique", two, []string{two}, [][]string{{"a.first-key", "b.second-key"}}},
		{"proposed only inside a key", "Keep this until the decision (`draft.proposed-key`)", nil, nil},
		{"reproposed", "reproposed until (`draft.taken-key`) is decided", nil, nil},
		{"until on the next line", "Mark both *proposed* the decision (`draft.taken-key`)\nuntil the record exists", nil, nil},
		{"no decided word", "Mark both *proposed* until adj records it (`draft.taken-key`)", nil, nil},
		{"no until word", "Mark both *proposed* once the decision exists (`draft.taken-key`)", nil, nil},
		{"decided only inside a key", "Mark both *proposed* until adj records it (`draft.decided-key`)", nil, nil},
		{"no key", "Mark both *proposed* until the decision", nil, nil},
		{"bare key", "Mark both *proposed* until adj draft.taken-key is decided", nil, nil},
		{"only the matching line", "Leave this line alone.\n" + second, []string{second}, [][]string{{"z.only-key"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := proposedUntilDecidedLines(tc.body)
			if len(got) != len(tc.keys) {
				t.Fatalf("lines = %+v, want %d", got, len(tc.keys))
			}
			for i := range got {
				if got[i].text != tc.texts[i] || !reflect.DeepEqual(got[i].keys, tc.keys[i]) {
					t.Fatalf("line %d = %+v, want text %q keys %v", i, got[i], tc.texts[i], tc.keys[i])
				}
			}
		})
	}
}

func TestProposedUntilDecidedFindings(t *testing.T) {
	line := "  Mark both *proposed* until adj records the decision (`draft.taken-key`)  "
	trimmed := strings.TrimSpace(line)
	want := "Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + trimmed
	t.Run("decided", func(t *testing.T) {
		got := ProposedUntilDecidedFindings(line, func(string) (string, int, error) {
			return "decided", 748, nil
		})
		if !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("findings = %q, want %q", got, []string{want})
		}
	})
	for _, tc := range []struct {
		name, state string
		id          int
		err         error
	}{
		{"open", "open", 12, nil},
		{"closed", "closed", 12, nil},
		{"not found", "not found", 9, nil},
		{"decided without id", "decided", 0, nil},
		{"error", "decided", 748, errors.New("locked")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ProposedUntilDecidedFindings(line, func(string) (string, int, error) {
				return tc.state, tc.id, tc.err
			})
			if len(got) != 0 {
				t.Fatalf("findings = %q, want none", got)
			}
		})
	}
	t.Run("each key once", func(t *testing.T) {
		first := "Keep proposed until (`draft.taken-key`) is decided"
		second := "Also proposed until (`draft.taken-key`) and (`other.open-key`) are decided"
		var calls []string
		got := ProposedUntilDecidedFindings(first+"\n"+second, func(key string) (string, int, error) {
			calls = append(calls, key)
			if key == "other.open-key" {
				return "open", 3, nil
			}
			return "decided", 748, nil
		})
		if wantCalls := []string{"draft.taken-key", "other.open-key"}; !reflect.DeepEqual(calls, wantCalls) {
			t.Fatalf("checks = %v, want %v", calls, wantCalls)
		}
		wantFindings := []string{
			"Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + first,
			"Implement step says to mark a change proposed until draft.taken-key is decided, but adj check reports it decided (adj 748): " + second,
		}
		if !reflect.DeepEqual(got, wantFindings) {
			t.Fatalf("findings = %#v, want %#v", got, wantFindings)
		}
	})
}

func decisionKeysHarness(t *testing.T, diff, spec, paths, failure string, adj bool, files map[string]string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = adj }
		o.routesFor = func(P, W string) []clitest.Route {
			full := clitest.Route{Tool: "git", Args: []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}, Stdout: diff}
			if failure == "diff" {
				full.Exit = 1
			}
			changed := paths
			if changed == "" {
				// The branch read lists the doc the diff names, so the round is not empty (S1452).
				changed = "docs/x.md\x00"
			}
			routes := baseOverlayRoutes(W, changed, "", full)
			if failure == "branch" {
				routes[0].Exit = 1
			}
			if spec != "" {
				routes = append(routes, clitest.Route{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: strings.Replace(sliceJSON(), "Because.", spec, 1)})
			}
			routes = append(routes, clitest.Route{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v1","version":1}`})
			for _, state := range []string{"missing", "decided", "open", "closed", "error"} {
				out := "{}"
				if state != "missing" && state != "error" {
					out = fmt.Sprintf(`{"%s":[{"id":42,"key":"test.%s"}]}`, state, state)
				}
				route := clitest.Route{Tool: "adj", Args: []string{"check", "test." + state, "--json", "--root", P}, Stdout: out}
				if state == "error" {
					route.Exit = 1
				}
				routes = append(routes, route)
			}
			for _, rec := range []struct{ id, status string }{{"42", "decided"}, {"43", "open"}, {"44", "closed"}, {"45", ""}} {
				route := clitest.Route{Tool: "adj", Args: []string{"show", rec.id, "--json", "--root", P}, Stdout: fmt.Sprintf(`{"id":%s,"key":"test.%s","status":%q}`, rec.id, rec.status, rec.status)}
				if rec.status == "" {
					route.Stdout, route.Exit = "", 1
				}
				routes = append(routes, route)
			}
			for _, rec := range []struct{ id, key, decision string }{{"46", "tool-feedback.ork-abc", "file"}, {"47", "test.choice", "keep-two\nbecause the second line is longer"}} {
				routes = append(routes, clitest.Route{Tool: "adj", Args: []string{"show", rec.id, "--json", "--root", P}, Stdout: fmt.Sprintf(`{"id":%s,"key":%q,"status":"decided","decision":%q}`, rec.id, rec.key, rec.decision)})
			}
			routes = append(routes, clitest.Route{Tool: "adj", Args: []string{"check", "tool-feedback.ork-def", "--json", "--root", P}, Stdout: `{"decided":[{"id":48,"key":"tool-feedback.ork-def","status":"decided","decision":"drop"}]}`})
			routes = append(routes, clitest.Route{Tool: "adj", Args: []string{"show", "49", "--json", "--root", P}, Exit: 1, Stdout: `{"error":{"code":"not_found","message":"record not found: id 49","command":"show"}}`})
			return append(routes, ucsWorktree(P, W)...)
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	ucsWrite(t, h, files)
	return h
}

func decisionSection(t *testing.T, h *harness, role, title string) string {
	t.Helper()
	brief := staleDocsRequest(t, h, role).Brief
	_, body, ok := strings.Cut(brief, "## "+title+"\n\n")
	if !ok {
		t.Fatalf("%s lacks %s", role, title)
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body
}

func TestUnfoundDecisionKeysSection(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.missing\n+adj test.decided\n+adj test.open\n+adj test.closed\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, "Decision keys not found")
		if !strings.Contains(body, "- `test.missing`") {
			t.Errorf("missing key absent: %s", body)
		}
		for _, key := range []string{"test.decided", "test.open", "test.closed"} {
			if strings.Contains(body, key) {
				t.Errorf("nonmissing key %s listed: %s", key, body)
			}
		}
	}
}

func TestDecisionCitationPaths(t *testing.T) {
	diff := decisionDiff("internal/engine/y.go", "+adj a.first\n+adj a.first\n") + "\n" +
		decisionDiff("docs/x.md", "+adj a.first\n+adj b.middle\n") + "\n" +
		decisionDiff("internal/engine/z_test.go", "+adj a.first\n+adj c.skipped\n")
	lines, _ := decisionDiffLines(diff)
	got := decisionCitationPaths(lines)
	want := map[string][]string{
		"a.first":  {"docs/x.md", "internal/engine/y.go"},
		"b.middle": {"docs/x.md"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func decisionNote(t *testing.T, h *harness, role string) string {
	t.Helper()
	return decisionSection(t, h, role, "Decision keys not found")
}

func TestUnfoundDecisionKeysNotesOlderBinary(t *testing.T) {
	diff := decisionDiff("docs/x.md", "+adj test.missing\n") + "\n" + decisionDiff("internal/engine/y.go", "+adj test.missing\n")
	h := decisionKeysHarness(t, diff, "", "", "", true, nil)
	h.deps.Behind = behindFunc(true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		body := decisionNote(t, h, role)
		if !strings.HasPrefix(body, decisionKeysOlderBinaryNote+"\n\n") {
			t.Errorf("%s body does not start with the note: %q", role, body)
		}
		if strings.Count(body, "older than this slice's code") != 1 {
			t.Errorf("%s: want the note once: %q", role, body)
		}
		if want := "- `test.missing` (cited in `docs/x.md`, `internal/engine/y.go`)"; !strings.Contains(body, want) {
			t.Errorf("%s lacks %q: %q", role, want, body)
		}
		if !strings.Contains(body, "These keys are cited as owner decisions but are not in adj.") {
			t.Errorf("%s lacks the intro: %q", role, body)
		}
	}
}

func TestUnfoundDecisionKeysUntrackedCitedIn(t *testing.T) {
	h := decisionKeysHarness(t, "", "", "docs/new.md\x00", "", true, map[string]string{"docs/new.md": "adj test.missing\n"})
	h.deps.Behind = behindFunc(true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		if body := decisionNote(t, h, role); !strings.Contains(body, "- `test.missing` (cited in `docs/new.md`)") {
			t.Errorf("%s: untracked cited-in absent: %q", role, body)
		}
	}
}

func TestUnfoundDecisionKeysNoNoteWhenBinaryCurrent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		behind func(context.Context, registry.Project) bool
	}{{"nil", nil}, {"false", behindFunc(false)}} {
		t.Run(tc.name, func(t *testing.T) {
			h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.missing\n"), "", "", "", true, nil)
			h.deps.Behind = tc.behind
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, role := range []string{RoleReviewer, RoleGate} {
				body := decisionNote(t, h, role)
				if strings.Contains(body, "older than this slice's code") || strings.Contains(body, "(cited in") {
					t.Errorf("%s: note or cited-in with the binary current: %q", role, body)
				}
				if !strings.Contains(body, "- `test.missing`\n") {
					t.Errorf("%s: plain key line absent: %q", role, body)
				}
			}
		})
	}
}

func TestUnfoundDecisionKeysNoNoteWithoutHits(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.decided\n"), "", "", "", true, nil)
	h.deps.Behind = behindFunc(true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		brief := staleDocsRequest(t, h, role).Brief
		if strings.Contains(brief, "## Decision keys not found\n") || strings.Contains(brief, "older than this slice's code") {
			t.Errorf("%s: section or note without hits", role)
		}
	}
	h = decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.error\n"), "", "", "", true, nil)
	h.deps.Behind = behindFunc(true)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		body := decisionNote(t, h, role)
		if !strings.Contains(body, "Check incomplete: ") || strings.Contains(body, "older than this slice's code") || strings.Contains(body, "(cited in") {
			t.Errorf("%s: want only the incomplete notice: %q", role, body)
		}
	}
}

func TestUnfoundDecisionKeysUntrackedFile(t *testing.T) {
	h := decisionKeysHarness(t, "", "", "docs/new.md\x00", "", true, map[string]string{"docs/new.md": "adj test.missing\n"})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		if body := decisionSection(t, h, role, "Decision keys not found"); !strings.Contains(body, "- `test.missing`") {
			t.Fatalf("untracked key absent: %s", body)
		}
	}
}

// ork:passes-on-base
// TestBranchDecisionLinesSkipsDeletedPath guards the S1813 skip of a renamed-from path in all three checks.
func TestBranchDecisionLinesSkipsDeletedPath(t *testing.T) {
	// git mv a.cs b.cs under --no-renames: a.cs appears only as a deletion, and
	// b.cs carries the added lines. The decision-key, proposed-text and friction
	// checks must give no "could not be read" notice for a.cs, and must still
	// read b.cs's added lines.
	diff := "diff --git a/a.cs b/a.cs\n--- a/a.cs\n+++ /dev/null\n@@ -1 +0,0 @@\n-adj test.gone\n" + decisionDiff("b.cs", "+adj test.missing\n+(*proposed*, adj 42)\n+r.OpenFriction(kind)\n")
	h := decisionKeysHarness(t, diff, "", "a.cs\x00b.cs\x00", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, "Decision keys not found")
		if strings.Contains(body, "a.cs could not be read") {
			t.Errorf("%s reports the renamed-from path: %s", role, body)
		}
		if !strings.Contains(body, "- `test.missing`") {
			t.Errorf("%s lacks the added citation in b.cs: %s", role, body)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		if strings.Contains(body, "a.cs could not be read") {
			t.Errorf("%s proposed-text section reports the renamed-from path: %s", role, body)
		}
		if !strings.Contains(body, "`b.cs`") || !strings.Contains(body, "adj 42, key test.decided, decided)") {
			t.Errorf("%s proposed-text section lacks the added line in b.cs: %s", role, body)
		}
	}
	if body, found := frictionEventBody(baseOverlayReviewer(t, h).Brief); !found || body != "The diff opens a friction event.\n\n"+frictionExplanation {
		t.Errorf("friction note: found=%v body=%q", found, body)
	}
}

func TestUnfoundDecisionKeysSkipsTestFiles(t *testing.T) {
	// One tracked and one untracked _test.go file cite a missing key; a non-test
	// file cites another. Only the non-test citation may be listed.
	h := decisionKeysHarness(t, decisionDiff("internal/x/a_test.go", "+adj test.missing\n"), "", "internal/x/new_test.go\x00docs/new.md\x00", "", true, map[string]string{
		"internal/x/new_test.go": "adj test.missing\n",
		"docs/new.md":            "adj test.decided\n",
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleReviewer, RoleGate} {
		brief := staleDocsRequest(t, h, role).Brief
		if strings.Contains(brief, "- `test.missing`") {
			t.Errorf("%s lists a _test.go citation", role)
		}
	}
}

// ork:passes-on-base
// The file case guards against skipping every read error: its path is ENOTDIR, not ENOENT (S1813).
func TestUnfoundDecisionKeysAdvisory(t *testing.T) {
	for _, failure := range []string{"adj", "diff", "branch", "file", "disabled"} {
		t.Run(failure, func(t *testing.T) {
			path := ""
			if failure == "file" {
				// docs/x.md is a file, so Lstat fails with ENOTDIR, not ENOENT. A missing
				// file is not an error here: it may be deleted or renamed (S1813).
				path = "docs/x.md/missing.md\x00"
			}
			h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.error\n"), "", path, failure, failure != "disabled", map[string]string{"docs/x.md": "plain\n"})
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, role := range []string{RoleReviewer, RoleGate} {
				if failure == "disabled" {
					if strings.Contains(staleDocsRequest(t, h, role).Brief, "## Decision keys not found\n") {
						t.Fatal("section without adj")
					}
					continue
				}
				body := decisionSection(t, h, role, "Decision keys not found")
				want := "Check incomplete"
				if failure == "adj" {
					want = "Check incomplete: adj check test.error could not be read"
				}
				if failure == "file" {
					want = "docs/x.md/missing.md could not be read"
				}
				if !strings.Contains(body, want) {
					t.Fatalf("missing %q: %s", want, body)
				}
			}
		})
	}
}

func TestUnfoundDecisionKeysOneCheckPerKey(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.missing\n+adj test.missing\n+adj test.decided\n"), "`test.decided` is open", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		decisionSection(t, h, role, "Decision keys not found")
		decisionSection(t, h, role, "Spec text calls a decided key open")
	}
	if got := len(h.calls("adj", "check", "test.missing")); got != 3 {
		t.Fatalf("duplicate citation checks = %d, want 3", got)
	}
	// decisionPathsSection keeps its independent reviewer check; the two
	// sections share one additional check in each of the three role rounds.
	if got := len(h.calls("adj", "check", "test.decided")); got != 4 {
		t.Fatalf("shared key checks = %d, want 4", got)
	}
}

func TestSpecCallsDecidedKeyOpen(t *testing.T) {
	for _, state := range []string{"decided", "open", "closed", "missing"} {
		t.Run(state, func(t *testing.T) {
			line := "`test." + state + "` is open"
			h := decisionKeysHarness(t, "", line, "", "", true, nil)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, role := range []string{RoleReviewer, RoleGate} {
				if state != "decided" {
					if strings.Contains(staleDocsRequest(t, h, role).Brief, "## Spec text calls a decided key open\n") {
						t.Fatal("flagged undecided key")
					}
					continue
				}
				body := decisionSection(t, h, role, "Spec text calls a decided key open")
				for _, want := range []string{"Why", line, "42"} {
					if !strings.Contains(body, want) {
						t.Errorf("missing %q: %s", want, body)
					}
				}
			}
		})
	}
}

// The implementer sees both advisory sections for its own spec and diff (S651,
// adj 721).
func TestImplementerBriefDecisionSections(t *testing.T) {
	spec := "`test.decided` is open\\n`test.open` is open"
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.missing\n+adj test.decided\n"), spec, "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	specBody := decisionSection(t, h, RoleImplementer, "Spec text calls a decided key open")
	if !strings.Contains(specBody, "test.decided") {
		t.Errorf("decided key absent: %s", specBody)
	}
	if strings.Contains(specBody, "test.open") {
		t.Errorf("open key listed: %s", specBody)
	}
	diffBody := decisionSection(t, h, RoleImplementer, "Decision keys not found")
	if !strings.Contains(diffBody, "- `test.missing`") {
		t.Errorf("missing key absent: %s", diffBody)
	}
	if strings.Contains(diffBody, "test.decided") {
		t.Errorf("decided key listed: %s", diffBody)
	}
	brief := staleDocsRequest(t, h, RoleImplementer).Brief
	if strings.Index(brief, "## Decision keys not found") > strings.Index(brief, "## Spec text calls a decided key open") {
		t.Error("sections out of order")
	}
}

func TestImplementerBriefDecisionSectionsAdvisory(t *testing.T) {
	for _, failure := range []string{"adj", "diff", "branch", "disabled"} {
		t.Run(failure, func(t *testing.T) {
			h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.error\n"), "", "", failure, failure != "disabled", nil)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			brief := staleDocsRequest(t, h, RoleImplementer).Brief
			if failure == "disabled" {
				for _, title := range []string{"Decision keys not found", "Spec text calls a decided key open"} {
					if strings.Contains(brief, "## "+title+"\n") {
						t.Fatalf("%s section without adj", title)
					}
				}
				return
			}
			body := decisionSection(t, h, RoleImplementer, "Decision keys not found")
			want := "Check incomplete"
			if failure == "adj" {
				want = "Check incomplete: adj check test.error could not be read"
			}
			if !strings.Contains(body, want) {
				t.Fatalf("missing %q: %s", want, body)
			}
		})
	}
}

func TestSpecCallsDecidedKeyOpenAdvisory(t *testing.T) {
	for _, adj := range []bool{true, false} {
		t.Run(fmt.Sprint(adj), func(t *testing.T) {
			h := decisionKeysHarness(t, "", "`test.error` is open", "", "", adj, nil)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, role := range []string{RoleReviewer, RoleGate} {
				if !adj {
					if strings.Contains(staleDocsRequest(t, h, role).Brief, "## Spec text calls a decided key open\n") {
						t.Fatal("section without adj")
					}
					continue
				}
				if body := decisionSection(t, h, role, "Spec text calls a decided key open"); !strings.Contains(body, "Check incomplete: adj check test.error could not be read") {
					t.Fatalf("missing incomplete notice: %s", body)
				}
			}
		})
	}
}

// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

const proposedTitle = "Proposed text cites a decided record"

func TestProposedCitedLines(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ids        []int
		keys       []string
	}{
		{"citation closes the sentence before the marker", "rule (adj 505, adj 667). *Proposed (S929):* the brief says x.", nil, nil},
		{"citation in the marker sentence", "Old rule (adj 505). *Proposed (S929, adj 12):* x.", []int{12}, nil},
		{"citation after the marker sentence", "*Proposed (S1):* x cites adj 12. Then adj 13 decided it.", []int{12}, nil},
		{"two marker sentences", "*Proposed* (adj 3). Plain adj 4. *proposed* (adj b.key).", []int{3}, []string{"b.key"}},
		{"key before the marker", "See adj a.key. *Proposed (S1):* x.", nil, nil},
		{"exclamation before the marker", "Old rule (adj 505)!\t*Proposed:* x.", nil, nil},
		{"question after the marker", "*Proposed:* x cites adj 12?\nThen adj 13 decided it.", []int{12}, nil},
		{"insertion quote", "After `old text (adj 655).` add: `*Proposed (S1, adj 873):* new.`", []int{873}, nil},
		{"lower-case before quote", "add before `x, adj 7` the line `*proposed* (adj 8)`", []int{8}, nil},
		{"replace quote", "replace `adj a.old-key` with `*Proposed* (adj b.new-key)`", nil, []string{"b.new-key"}},
		{"only in quote", "*Proposed:* add after `adj 9 said so`.", nil, nil},
		{"proposed only in old quote", "change `proposed adj 7` to `adj 8`", nil, nil},
		{"star proposed with adj id", "(*proposed*, S733, adj 752)", []int{752}, nil},
		{"capital proposed with semicolon", "*Proposed* (S731; adj 760)", []int{760}, nil},
		{"decision id", "proposed, decision 12", []int{12}, nil},
		{"adj key", "proposed, adj a.key", nil, []string{"a.key"}},
		{"id and key", "proposed, adj 12 and adj 12, adj b.key, adj a.key", []int{12}, []string{"a.key", "b.key"}},
		{"no proposed word", "adj 752 decided it", nil, nil},
		{"proposed only inside a cited key", "adj a.proposed-key", nil, nil},
		{"proposed inside a bracketed key", "see [a.proposed-key] and adj 7", nil, nil},
		{"reproposed", "reproposed, adj 752", nil, nil},
		{"proposedly", "proposedly, adj 752", nil, nil},
		{"proposed without a record", "proposed in S733 only", nil, nil},
		// S1381: a quoted span that locates existing text is not cited by the new text.
		{"starts anchor", `After the paragraph that starts "*Proposed (S805, adj 822):* x prints", add: "*Decided (S983, adj 983):* y."`, nil, nil},
		{"ends anchor, proposed new text", `Extend the line that ends "x (adj 5)." in place with: " *Proposed (S1, adj 8):* y."`, []int{8}, nil},
		{"two anchors", `Add a paragraph between the paragraph that starts "*Proposed (S524, adj 677" (it ends "stay.") and the next one: "(S1315, adj 980) z."`, nil, nil},
		{"starts with anchor", `After the line that starts with "*proposed* (adj 7)" add "w."`, nil, nil},
		{"ends backtick anchor", "After the paragraph that ends `x (adj 5).`, add a new paragraph: *Proposed (S1):* y.", nil, nil},
		{"remove quote", "remove the `*Proposed (S993):*` marker; adj 861 decides it.", nil, nil},
		{"negated marker", "No *Proposed* marker: adj 904 is decided.", nil, nil},
		{"not proposed", "This is not proposed, adj 7 decides it.", nil, nil},
		{"no that does not negate", "*Proposed (S1):* no change to adj 7.", []int{7}, nil},
		{"add after quote keeps new text", `add after "old (adj 5)": "*Proposed (S1, adj 8):* new."`, []int{8}, nil},
		// S1219: a proposed marker attached to a different slice than the decided record cited on the same line.
		{"slice marker after a citation", "it until S1103 (adj 927); ork dashboard (S1101, *proposed*) serves its pages.", nil, nil},
		{"slice marker with a later proposed word", "it until S1103 (adj 927); ork dashboard (S1101, *proposed*) is the proposed path.", []int{927}, nil},
		{"group without a slice id", "adj 12 (*proposed*) here.", []int{12}, nil},
		{"slice marker with lower-case s is not a slice id", "adj 12 (s1, *proposed*).", []int{12}, nil},
		// S1360: a removed Proposed marker, and a double-quoted example after such as, for example, for instance or e.g.
		{"drop the marker", "Drop the *Proposed* marker; adj 861 decides it.", nil, nil},
		{"removes the marker", "Removes the Proposed marker from the paragraph (adj 861).", nil, nil},
		{"delete the marker", "Delete the *Proposed* marker (adj 861).", nil, nil},
		{"such as example", `Add a line such as "*Proposed (S1, adj 8):* x." here.`, nil, nil},
		{"for example", `Add a line, for example "*Proposed (S1, adj 8):* x.", here.`, nil, nil},
		{"for instance", `Add a line, for instance "*Proposed (S1, adj 8):* x.", here.`, nil, nil},
		{"e.g.", `Add a line, e.g. "*Proposed (S1, adj 8):* x.", here.`, nil, nil},
		{"for example with a comma", `Add a line, for example, "*Proposed (S1, adj 8):* x.", here.`, nil, nil},
		{"such as with a colon", `Add a line such as: "*Proposed (S1, adj 8):* x." here.`, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := proposedCitedLines([]decisionLine{{"docs/x.md", tc.text}})
			if tc.ids == nil && tc.keys == nil {
				if len(got) != 0 {
					t.Fatalf("got %+v, want nothing", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %+v, want one line", got)
			}
			if got[0].path != "docs/x.md" || got[0].text != tc.text {
				t.Errorf("path/text = %q %q", got[0].path, got[0].text)
			}
			if !slices.Equal(got[0].ids, tc.ids) {
				t.Errorf("ids = %v, want %v", got[0].ids, tc.ids)
			}
			if !slices.Equal(got[0].keys, tc.keys) {
				t.Errorf("keys = %v, want %v", got[0].keys, tc.keys)
			}
		})
	}
}

func TestProposedStepCitesReadsTheWholeStep(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ids        []int
		keys       []string
	}{
		{"citation in another sentence", "5. Add the paragraph (adj 963). Mark the new text *proposed*.", []int{963}, nil},
		{"key in another sentence", "5. Add it (adj a.key). Mark the new text *proposed*.", nil, []string{"a.key"}},
		{"no proposed word", "5. Add the paragraph (adj 963). Mark the new text.", nil, nil},
		{"proposed without a citation", "5. Mark the new text *proposed*.", nil, nil},
		// S1360: the quoted anchor's citation is not the step's citation, and a removed Proposed marker does not say proposed.
		{"anchor opening cites a record, new paragraph proposed", `5. After the paragraph that starts "x (adj 822)." add a new paragraph: *Proposed (S1106):* y.`, nil, nil},
		{"anchor cites a record, new sentence cites another", `5. After the paragraph that starts "x (adj 822)." add a new paragraph: *Proposed (S1106):* y cites adj 8.`, []int{8}, nil},
		{"anchor cites a key, new paragraph proposed", `5. After the paragraph that starts "x (adj a.old-key)." add a new paragraph: *Proposed (S1106):* y.`, nil, nil},
		{"removes a plain proposed marker", "5. Remove the *Proposed* marker from the paragraph (adj 963).", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := proposedStepCites([]decisionLine{{"S1 Implement", tc.text}})
			if tc.ids == nil && tc.keys == nil {
				if len(got) != 0 {
					t.Fatalf("got %+v, want nothing", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %+v, want one step", got)
			}
			if got[0].path != "S1 Implement" || got[0].text != tc.text {
				t.Errorf("path/text = %q %q", got[0].path, got[0].text)
			}
			if !slices.Equal(got[0].ids, tc.ids) || !slices.Equal(got[0].keys, tc.keys) {
				t.Errorf("ids = %v keys = %v, want %v %v", got[0].ids, got[0].keys, tc.ids, tc.keys)
			}
		})
	}
	// The diff-line check still reads only the proposed sentence.
	if got := proposedCitedLines([]decisionLine{{"S1 Implement", "5. Add the paragraph (adj 963). Mark the new text *proposed*."}}); len(got) != 0 {
		t.Fatalf("proposedCitedLines got %+v, want nothing", got)
	}
}

func TestProposedDecidedSectionFlagsDecidedRecord(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+(*proposed*, S733, adj 42)\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		for _, want := range []string{"`docs/x.md`", "(*proposed*, S733, adj 42)", "adj 42", "adj 42, key test.decided, decided)", "This check is advisory and does not block the run."} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %q: %s", role, want, body)
			}
		}
	}
}

func TestProposedDecidedSectionNamesTheDecision(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+*proposed* (adj 46)\n+*proposed* (adj 47)\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		hit := func(id string) string {
			for _, line := range strings.Split(body, "\n") {
				if strings.HasPrefix(line, "- ") && strings.Contains(line, "(adj "+id+", key ") {
					return line
				}
			}
			t.Fatalf("%s has no hit for adj %s: %s", role, id, body)
			return ""
		}
		tool, choice := hit("46"), hit("47")
		for _, want := range []string{"adj 46, key tool-feedback.ork-abc, decided: file", "only files the need"} {
			if !strings.Contains(tool, want) {
				t.Errorf("%s adj 46 hit lacks %q: %s", role, want, tool)
			}
		}
		if want := "adj 47, key test.choice, decided: keep-two)"; !strings.Contains(choice, want) {
			t.Errorf("%s adj 47 hit lacks %q: %s", role, want, choice)
		}
		if strings.Contains(choice, "only files the need") {
			t.Errorf("%s adj 47 hit says only files the need: %s", role, choice)
		}
		if want := "The decided option is shown; a tool-feedback record only decides to file the need."; !strings.Contains(body, want) {
			t.Errorf("%s lead lacks %q: %s", role, want, body)
		}
	}
}

// A record cited by key carries its decision from adj check (Implement step 2).
func TestProposedDecidedSectionNamesTheDecisionByKey(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+proposed, adj tool-feedback.ork-def\n+proposed, adj test.decided\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		var byKey, plain string
		for _, line := range strings.Split(body, "\n") {
			switch {
			case strings.Contains(line, "(adj 48, "):
				byKey = line
			case strings.Contains(line, "(adj 42, "):
				plain = line
			}
		}
		for _, want := range []string{"adj 48, key tool-feedback.ork-def, decided: drop)", "only files the need"} {
			if !strings.Contains(byKey, want) {
				t.Errorf("%s adj 48 hit lacks %q: %s", role, want, body)
			}
		}
		if want := "adj 42, key test.decided, decided)"; !strings.Contains(plain, want) || strings.Contains(plain, "only files the need") {
			t.Errorf("%s adj 42 hit is not %q alone: %s", role, want, body)
		}
	}
}

func TestProposedDecisionLabel(t *testing.T) {
	long := strings.Repeat("é", 81)
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"  file  ", "file"},
		{"keep-two\nbecause", "keep-two"},
		{strings.Repeat("é", 80), strings.Repeat("é", 80)},
		{long, strings.Repeat("é", 80) + "..."},
	} {
		if got := proposedDecisionLabel(tc.in); got != tc.want {
			t.Errorf("proposedDecisionLabel(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestProposedDecidedSectionSkipsUndecided(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+(*proposed*, adj 43)\n+proposed, adj 44\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		if strings.Contains(staleDocsRequest(t, h, role).Brief, "## "+proposedTitle+"\n") {
			t.Errorf("%s flags an open or closed record", role)
		}
	}
}

func TestProposedDecidedSectionKey(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+proposed, adj test.decided\n+proposed, adj test.open\n+proposed, adj test.missing\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		for _, want := range []string{"proposed, adj test.decided", "adj 42", "key test.decided"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %q: %s", role, want, body)
			}
		}
		for _, bad := range []string{"test.open", "test.missing"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s flags %s: %s", role, bad, body)
			}
		}
	}
}

func TestProposedDecidedSectionSkipsExcludedPaths(t *testing.T) {
	line := "+(*proposed*, adj 42)\n"
	var diff []string
	for _, path := range []string{".slicer/x.md", "decisions/x.md", "landed-changed/S1.md", "internal/engine/y_test.go", "internal/engine/x.go", "docs/x_test.md"} {
		diff = append(diff, decisionDiff(path, line))
	}
	h := decisionKeysHarness(t, strings.Join(diff, "\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		for _, want := range []string{"`internal/engine/x.go`", "`docs/x_test.md`"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s: %s", role, want, body)
			}
		}
		for _, bad := range []string{"`.slicer/x.md`", "`decisions/x.md`", "`landed-changed/S1.md`", "`internal/engine/y_test.go`"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s flags %s: %s", role, bad, body)
			}
		}
	}
}

func TestProposedDecidedSectionUntrackedFile(t *testing.T) {
	h := decisionKeysHarness(t, "", "", "docs/new.md\x00", "", true, map[string]string{"docs/new.md": "(*proposed*, adj 42)\n"})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		if !strings.Contains(body, "`docs/new.md`") || !strings.Contains(body, "adj 42") {
			t.Errorf("%s: untracked line absent: %s", role, body)
		}
	}
}

func TestProposedDecidedSectionSkipsAbsentRecord(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+(*proposed*, adj 49)\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "## "+proposedTitle+"\n") {
			t.Fatalf("%s has proposed-decided section for absent record 49", req.Role)
		}
	}
}

func TestProposedDecidedSectionAdvisory(t *testing.T) {
	for _, failure := range []string{"adj", "diff", "branch", "disabled"} {
		t.Run(failure, func(t *testing.T) {
			h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+(*proposed*, adj 45)\n"), "", "", failure, failure != "disabled", nil)
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
				if failure == "disabled" {
					if strings.Contains(staleDocsRequest(t, h, role).Brief, "## "+proposedTitle+"\n") {
						t.Fatalf("%s: section without adj", role)
					}
					continue
				}
				body := decisionSection(t, h, role, proposedTitle)
				want := "Check incomplete"
				if failure == "adj" {
					want = "Check incomplete: adj 45 could not be read"
				}
				if !strings.Contains(body, want) {
					t.Fatalf("%s lacks %q: %s", role, want, body)
				}
				if strings.Contains(body, "`docs/x.md`") {
					t.Errorf("%s lists a line for an unreadable record: %s", role, body)
				}
			}
		})
	}
}

func TestProposedDecidedReadsEachRecordOnce(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+(*proposed*, adj 42)\n+proposed, decision 42\n"), "", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		body := decisionSection(t, h, role, proposedTitle)
		for _, want := range []string{"(*proposed*, adj 42)", "proposed, decision 42"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %q: %s", role, want, body)
			}
		}
	}
	if got := len(h.calls("adj", "show", "42")); got != 3 {
		t.Fatalf("adj show 42 calls = %d, want 3", got)
	}
}

func TestDecisionAdvisorySectionsOrder(t *testing.T) {
	h := decisionKeysHarness(t, decisionDiff("docs/x.md", "+adj test.missing\n+(*proposed*, adj 42)\n"), "`test.decided` is open", "", "", true, nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	brief := staleDocsRequest(t, h, RoleImplementer).Brief
	last := -1
	for _, title := range []string{"Decision keys not found", "Spec text calls a decided key open", proposedTitle} {
		i := strings.Index(brief, "\n## "+title+"\n")
		if i < 0 {
			t.Fatalf("brief lacks %s", title)
		}
		if i <= last {
			t.Errorf("%s is out of order", title)
		}
		last = i
	}
}

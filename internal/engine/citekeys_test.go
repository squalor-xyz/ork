// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func TestDecisionIDsSkipDates(t *testing.T) {
	got := decisionIDs("decision 2026-11-17 (adj 408, x) and adj 12, adj #7, decision 2026-12-01")
	if want := []string{"408", "12", "7"}; !slices.Equal(got, want) {
		t.Errorf("decisionIDs = %q, want %q", got, want)
	}
	if got, want := decisionIDs("see adj 12-step"), []string{"12"}; !slices.Equal(got, want) {
		t.Errorf("decisionIDs(adj 12-step) = %q, want %q", got, want)
	}
	if got := decisionIDs("no citation here"); got != nil {
		t.Errorf("decisionIDs without a citation = %q, want nil", got)
	}
}

func TestDecisionIDsReadsListContinuations(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"adj 926, 946, 947", []string{"926", "946", "947"}},
		{"adj 960 and 961", []string{"960", "961"}},
		{"adj 960 or 961", []string{"960", "961"}},
		{"adj 1, 2, and 3", []string{"1", "2", "3"}},
		{"adj #7, #8", []string{"7", "8"}},
		{"decision 12, 2026-11-17", []string{"12"}},
		{"adj 408, x", []string{"408"}},
		{"adj 7, 3 slices later", []string{"7"}},
		{"adj 7, 3.", []string{"7", "3"}},
		{"(adj 7, 9)", []string{"7", "9"}},
		{"adj 5 and S12", []string{"5"}},
		{"adj 7, 3.5", []string{"7"}},
		{"adj 7, 3rd", []string{"7"}},
		{"adj 7 and 8 and 9", []string{"7", "8", "9"}},
		{"adj 7, adj 8", []string{"7", "8"}},
	} {
		if got := decisionIDs(tc.text); !slices.Equal(got, tc.want) {
			t.Errorf("decisionIDs(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

// TestDecisionIDsIgnoresDecidedRecordPhrase is a guard: "decided record 12" is
// not a citation, because only "adj" and "decision" are read before a number
// (S1306). The same text with "adj 7" added still reads 7.
// ork:passes-on-base
func TestDecisionIDsIgnoresDecidedRecordPhrase(t *testing.T) {
	if got := decisionIDs("roles.helper-bound (decided record 12)"); got != nil {
		t.Errorf("decisionIDs(decided record 12) = %q, want nil", got)
	}
	if got, want := decisionIDs("roles.helper-bound (decided record 12, adj 7)"), []string{"7"}; !slices.Equal(got, want) {
		t.Errorf("decisionIDs with adj 7 = %q, want %q", got, want)
	}
}

func TestProposedCitedLinesSkipDates(t *testing.T) {
	got := proposedCitedLines([]decisionLine{{"docs/x.md", "*proposed* (decision 2026-11-17, adj 42)"}})
	if len(got) != 1 {
		t.Fatalf("got %+v, want one line", got)
	}
	if want := []int{42}; !slices.Equal(got[0].ids, want) {
		t.Errorf("ids = %v, want %v", got[0].ids, want)
	}
}

func TestAdjKeyCandidate(t *testing.T) {
	for _, key := range []string{"e.stop", "z.go", "a.go", "spec-draft.md", "notes.txt", "x.yaml", "dashboard.js", "site.css"} {
		if adjKeyCandidate(key) {
			t.Errorf("adjKeyCandidate(%q) = true, want false", key)
		}
	}
	for _, key := range []string{"cli.json", "spec.check", "changelog.correct-entry", "roles.helper-bound"} {
		if !adjKeyCandidate(key) {
			t.Errorf("adjKeyCandidate(%q) = false, want true", key)
		}
	}
}

func TestIsWireMethod(t *testing.T) {
	for _, name := range []string{"spec.check", "spec.draft", "spec.draft-apply", "spec.answer", "wave.start"} {
		if !IsWireMethod(name) {
			t.Errorf("IsWireMethod(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"spec.check-command-finding", "changelog.correct-entry"} {
		if IsWireMethod(name) {
			t.Errorf("IsWireMethod(%q) = true, want false", name)
		}
	}
}

// citeKeysSlice is one slice's JSON whose Why section is why.
func citeKeysSlice(t *testing.T, why string) []byte {
	return citeKeysSliceWith(t, slicercli.Section{Heading: "Why", Body: why})
}

func citeKeysSliceWith(t *testing.T, sections ...slicercli.Section) []byte {
	t.Helper()
	raw, err := json.Marshal(slicercli.Detail{
		Item:  slicercli.Item{ID: "S1", Title: "One"},
		Slice: &slicercli.Spec{ID: "S1", Title: "One", Sections: sections},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

const citeKeysProposed = "5. In docs/design.md add a paragraph starting *Proposed (S1, adj 12):* that says X."
const citeKeysProposedFlag = "Proposed text cites decided adj 12 (key changelog.correct-entry) in S1 Implement: " + citeKeysProposed

func TestSpecCitedDecisionsProposedLineFormatting(t *testing.T) {
	for _, tc := range []struct {
		name, key, line, want string
	}{
		{"deduplicate", "changelog.correct-entry", "Proposed adj 12 and adj changelog.correct-entry.", "Proposed adj 12 and adj changelog.correct-entry."},
		{"no-key", "", "Proposed adj 12.", "Proposed adj 12."},
		{"runes", "changelog.correct-entry", "Proposed adj 12 " + strings.Repeat("界", 190), "Proposed adj 12 " + strings.Repeat("界", 184) + "..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check, show, _, _ := citeKeysFakes(nil)
			keyShow := func(id int) (*adjcli.Record, error) {
				r, err := show(id)
				if r != nil {
					r.Key = tc.key
				}
				return r, err
			}
			raw := citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: "  " + tc.line + "  \n\nProposed adj 12 again."})
			view, err := SpecViewOf(raw, check, keyShow)
			label := "key " + tc.key
			if tc.key == "" {
				label = "no key"
			}
			prefix := "Proposed text cites decided adj 12 (" + label + ") in S1 Implement: "
			want := []string{prefix + tc.want, prefix + "Proposed adj 12 again."}
			if err != nil || !slices.Equal(view.ProposedDecided, want) {
				t.Fatalf("flags = %q, want %q; error %v", view.ProposedDecided, want, err)
			}
		})
	}
}

func TestSpecCitedDecisionsAbsentRecord(t *testing.T) {
	notFound := func(id int) (*adjcli.Record, error) {
		return nil, &clirun.ExitError{Tool: &clirun.ToolError{Code: "not_found", Message: "record not found: id " + strconv.Itoa(id), Command: "show"}}
	}
	t.Run("not found code", func(t *testing.T) {
		check, _, _, _ := citeKeysFakes(nil)
		sec := SpecCitedDecisions(citeKeysSlice(t, "Seen as ork adj 1116."), check, notFound)
		if sec == nil || !strings.Contains(sec.Body, "- adj 1116: not found") || strings.Contains(sec.Body, "Check incomplete") {
			t.Errorf("absent record section = %+v, want not-found line and no Check incomplete", sec)
		}
	})
	t.Run("plain error text", func(t *testing.T) {
		check, _, _, _ := citeKeysFakes(nil)
		sec := SpecCitedDecisions(citeKeysSlice(t, "See adj 1116."), check, func(int) (*adjcli.Record, error) {
			return nil, errors.New("not found")
		})
		if sec == nil || !strings.Contains(sec.Body, "Check incomplete: adj 1116 could not be read.") || strings.Contains(sec.Body, "- adj 1116: not found") {
			t.Errorf("plain error section = %+v, want Check incomplete and no not-found line", sec)
		}
	})
}

// TestSpecCitedDecisionsSkipsBacktickedIDs verifies that an adj id appearing
// only inside backticked spans in the slice text is not read (S1061, adj 989).
func TestSpecCitedDecisionsSkipsBacktickedIDs(t *testing.T) {
	check, show, _, shown := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Why", Body: "See adj 12."}, slicercli.Section{Heading: "Failing tests", Body: "Add a fake `adj show` route for id 46 and diff `+*proposed* (adj 46)` and `adj 47`."}), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	for _, bad := range []string{"adj 46", "adj 47"} {
		if strings.Contains(sec.Body, bad) {
			t.Errorf("section lists %q, should not (backticked fixture):\n%s", bad, sec.Body)
		}
	}
	if !strings.Contains(sec.Body, "adj 12") {
		t.Errorf("section does not list adj 12:\n%s", sec.Body)
	}
	for _, id := range []int{46, 47} {
		for _, got := range *shown {
			if got == id {
				t.Errorf("show called for %d, should be skipped (backticked fixture)", id)
			}
		}
	}
	if !slices.Equal(*shown, []int{12}) {
		t.Errorf("shown = %v, want [12]", *shown)
	}
}

// TestSpecCitedDecisionsKeepsAnIDCitedOutsideBackticksToo is a guard: an id
// cited both outside backticks and inside them is still read (S1061).
func TestSpecCitedDecisionsKeepsAnIDCitedOutsideBackticksToo(t *testing.T) {
	check, show, checked, shown := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Why", Body: "adj 12 decides it"}, slicercli.Section{Heading: "Failing tests", Body: "`adj 12` and `changelog.correct-entry`"}), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	if !strings.Contains(sec.Body, "adj 12") {
		t.Errorf("section does not list adj 12:\n%s", sec.Body)
	}
	if !slices.Equal(*shown, []int{12}) {
		t.Errorf("shown = %v, want [12]", *shown)
	}
	// A backticked key such as `changelog.correct-entry` is still checked.
	if !slices.Contains(*checked, "changelog.correct-entry") {
		t.Errorf("check did not call changelog.correct-entry: %v", *checked)
	}
}

// TestSpecCitedDecisionsIgnoresDecidedRecordPhrase is a guard: a phrase such as
// "decided record 12" in a Failing tests body (a fixture description) is not a
// cited adj id, so show is never called for 12 and the section does not list
// adj 12 (S1306).
// ork:passes-on-base
func TestSpecCitedDecisionsIgnoresDecidedRecordPhrase(t *testing.T) {
	check, show, _, shown := citeKeysFakes(nil)
	sec := SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Failing tests", Body: "- TestX: roles.helper-bound (decided record 12)"}), check, show)
	t.Log("phrase test ran")
	if slices.Contains(*shown, 12) {
		t.Errorf("show called for 12, want no call: %v", *shown)
	}
	if sec != nil && strings.Contains(sec.Body, "adj 12") {
		t.Errorf("section lists adj 12:\n%s", sec.Body)
	}
}

func TestSpecCitedDecisionsProposedOnlySection(t *testing.T) {
	sec := (specResolved{proposedDecided: []string{citeKeysProposedFlag}}).section()
	if sec == nil || !strings.Contains(sec.Body, "- "+citeKeysProposedFlag) {
		t.Fatalf("proposed-only section lost: %+v", sec)
	}
}

func TestSpecCitedDecisionsFlagsProposedForADecidedRecord(t *testing.T) {
	raw := citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: "1. Write the test.\n" + citeKeysProposed})
	check, show, _, shown := citeKeysFakes(nil)
	sec := SpecCitedDecisions(raw, check, show)
	if sec == nil || strings.Count(sec.Body, "- "+citeKeysProposedFlag) != 1 {
		t.Fatalf("missing unique proposed flag: %+v", sec)
	}
	if !slices.Equal(*shown, []int{12}) {
		t.Fatalf("show called with %v, want [12]", *shown)
	}
	check, show, _, shown = citeKeysFakes(nil)
	view, err := SpecViewOf(raw, check, show)
	if err != nil {
		t.Fatal(err)
	}
	// Inspect the wire field so this test also checks the API JSON name.
	b, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	var flags []string
	if err := json.Unmarshal(wire["proposed_decided"], &flags); err != nil || !slices.Equal(flags, []string{citeKeysProposedFlag}) {
		t.Fatalf("proposed_decided = %s, error %v", wire["proposed_decided"], err)
	}
	if !slices.Equal(*shown, []int{12}) {
		t.Fatalf("view show called with %v, want [12]", *shown)
	}
}

// S1273 step 2: the Implement scan reads the whole step, so a citation in a
// sentence other than the one that says proposed is flagged.
func TestSpecCitedDecisionsFlagsProposedStepCitingInAnotherSentence(t *testing.T) {
	line := "5. Add the paragraph (adj 12). Mark the new text *proposed*."
	check, show, _, _ := citeKeysFakes(nil)
	sec := SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: line}), check, show)
	want := "- Proposed text cites decided adj 12 (key changelog.correct-entry) in S1 Implement: " + line
	if sec == nil || !strings.Contains(sec.Body, want) {
		t.Fatalf("missing step-wide proposed flag: %+v", sec)
	}
}

func TestSpecCitedDecisionsFlagsProposedForADecidedKey(t *testing.T) {
	line := "Mark it *proposed* (adj changelog.correct-entry)."
	check, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSliceWith(t,
		slicercli.Section{Heading: "Why", Body: "See `changelog.correct-entry`."},
		slicercli.Section{Heading: "Implement", Body: line}), check, show)
	want := "- Proposed text cites decided adj 12 (key changelog.correct-entry) in S1 Implement: " + line
	if sec == nil || !strings.Contains(sec.Body, want) {
		t.Fatalf("missing key proposed flag: %+v", sec)
	}
}

func TestSpecCitedDecisionsNoProposedFlagForAnOpenRecord(t *testing.T) {
	raw := citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: citeKeysProposed})
	check, show, _, _ := citeKeysFakes(nil)
	sec := SpecCitedDecisions(raw, check, show)
	if sec == nil || !strings.Contains(sec.Body, citeKeysProposedFlag) {
		t.Fatalf("decided control lacks flag: %+v", sec)
	}
	openShow := func(id int) (*adjcli.Record, error) {
		r, err := show(id)
		if r != nil {
			r.Status = "open"
		}
		return r, err
	}
	sec = SpecCitedDecisions(raw, check, openShow)
	if sec == nil || strings.Contains(sec.Body, "Proposed text cites decided") {
		t.Fatalf("open record flagged: %+v", sec)
	}
}

func TestSpecCitedDecisionsProposedFlagOnlyInImplement(t *testing.T) {
	check, show, _, _ := citeKeysFakes(nil)
	sec := SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: citeKeysProposed}), check, show)
	if sec == nil || !strings.Contains(sec.Body, citeKeysProposedFlag) {
		t.Fatalf("Implement control lacks flag: %+v", sec)
	}
	sec = SpecCitedDecisions(citeKeysSliceWith(t, slicercli.Section{Heading: "Why", Body: citeKeysProposed}), check, show)
	if sec == nil || strings.Contains(sec.Body, "Proposed text cites decided") {
		t.Fatalf("Why section flagged: %+v", sec)
	}
}

// citeKeysFakes returns check and show closures that record their arguments.
// show answers only 12. check finds a record only for the keys in found.
func citeKeysFakes(found map[string]*adjcli.Record) (check func(string) (string, *adjcli.Record, error), show func(int) (*adjcli.Record, error), checked *[]string, shown *[]int) {
	checked, shown = &[]string{}, &[]int{}
	check = func(key string) (string, *adjcli.Record, error) {
		*checked = append(*checked, key)
		if r, ok := found[key]; ok {
			return r.Status, r, nil
		}
		return "not found", nil, nil
	}
	show = func(id int) (*adjcli.Record, error) {
		*shown = append(*shown, id)
		if id == 12 {
			return &adjcli.Record{ID: 12, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry", Decision: "Edit the entry in place", Rationale: "One file per slice"}, nil
		}
		return nil, errors.New("not found")
	}
	return check, show, checked, shown
}

var citeKeysEntry = &adjcli.Record{ID: 12, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry", Decision: "Edit the entry in place", Rationale: "One file per slice"}

const citeKeysWhy = "decision 2026-11-17 (adj 12, `changelog.correct-entry`). Calls `e.stop`, files `z.go` and `spec-draft.md`, method `spec.check`, missing `storage.missing-key`."

func TestSpecCitedDecisionsSkipsCodeNames(t *testing.T) {
	check, show, checked, shown := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSlice(t, citeKeysWhy), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	for _, want := range []string{"- adj 12 (key changelog.correct-entry, decided: Edit the entry in place)", "- storage.missing-key: not found"} {
		if !strings.Contains(sec.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, sec.Body)
		}
	}
	for _, bad := range []string{"2026", "e.stop", "z.go", "spec-draft.md", "spec.check"} {
		if strings.Contains(sec.Body, bad) {
			t.Errorf("body holds %q:\n%s", bad, sec.Body)
		}
	}
	if !slices.Equal(*shown, []int{12}) {
		t.Errorf("show called with %v, want [12]", *shown)
	}
	for _, bad := range []string{"e.stop", "z.go", "spec-draft.md"} {
		if slices.Contains(*checked, bad) {
			t.Errorf("check called with %q: %v", bad, *checked)
		}
	}
}

func TestSpecCitedDecisionsSkipsGoIndex(t *testing.T) {
	check, show, checked, _ := citeKeysFakes(nil)
	sec := SpecCitedDecisions(citeKeysSlice(t, "take `added := addedOf(f)[test.name]` and `m[cfg.key]`, but cite [storage.missing-key]."), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	if !strings.Contains(sec.Body, "- storage.missing-key: not found") {
		t.Errorf("body lacks missing key: %s", sec.Body)
	}
	for _, bad := range []string{"test.name", "cfg.key"} {
		if strings.Contains(sec.Body, bad) {
			t.Errorf("body holds %q: %s", bad, sec.Body)
		}
		if slices.Contains(*checked, bad) {
			t.Errorf("check called with %q: %v", bad, *checked)
		}
	}
}

func TestDecisionGoIndexConsumers(t *testing.T) {
	t.Run("open lines", func(t *testing.T) {
		if got := specOpenLines("open m[cfg.key] and [storage.missing-key]"); !slices.Equal(got, []string{"storage.missing-key"}) {
			t.Errorf("open keys = %v, want [storage.missing-key]", got)
		}
	})
	t.Run("proposed until decided", func(t *testing.T) {
		got := proposedUntilDecidedLines("proposed until decided m[cfg.key] and [storage.missing-key]")
		if len(got) != 1 || !slices.Equal(got[0].keys, []string{"storage.missing-key"}) {
			t.Errorf("proposed until keys = %+v, want [storage.missing-key]", got)
		}
	})
}

func TestDecisionBriefsSkipGoIndex(t *testing.T) {
	h, _ := citedHarness(t, "Use m[test.name].", true, citedRoutes)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		for _, title := range []string{"Cited decisions", "Decision changelog paths"} {
			_, body, _ := strings.Cut(req.Brief, "## "+title+"\n\n")
			body, _, _ = strings.Cut(body, "\n## ")
			if strings.Contains(body, "test.name") {
				t.Errorf("%s %s reads Go index: %s", req.Role, title, body)
			}
		}
	}
}

func TestSpecCitedDecisionsIndexPrefixes(t *testing.T) {
	for _, prefix := range []string{"a", "Z", "0", "_", ")", "]"} {
		t.Run(prefix, func(t *testing.T) {
			check, show, _, _ := citeKeysFakes(nil)
			sec := SpecCitedDecisions(citeKeysSlice(t, prefix+"[cfg.key] and [storage.missing-key]"), check, show)
			if sec == nil || strings.Contains(sec.Body, "cfg.key") || !strings.Contains(sec.Body, "- storage.missing-key: not found") {
				t.Errorf("index prefix %q: %+v", prefix, sec)
			}
		})
	}
}

func TestSpecCitedDecisionsKeepsAFoundWireName(t *testing.T) {
	check, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{
		"changelog.correct-entry": citeKeysEntry,
		"spec.check":              {ID: 99, Key: "spec.check", Status: "decided", Title: "A key named like a wire method"},
	})
	sec := SpecCitedDecisions(citeKeysSlice(t, citeKeysWhy), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	if want := "- adj 99 (key spec.check, decided): A key named like a wire method"; !strings.Contains(sec.Body, want) {
		t.Errorf("body lacks %q:\n%s", want, sec.Body)
	}
}

// codeNameRoot is a temp project root whose w/w.go declares the Go method
// (*roleWatch).touch (S993).
func codeNameRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCodeName(t, root)
	return root
}

func TestSkipCodeNamesDropsAGoMethod(t *testing.T) {
	root := codeNameRoot(t)
	inner := func(string) (string, *adjcli.Record, error) { return "not found", nil, nil }
	check := SkipCodeNames(root, inner)
	if _, record, err := check("watch.touch"); !errors.Is(err, ErrCodeName) || record != nil {
		t.Errorf("watch.touch = %v, %v, want ErrCodeName", record, err)
	}
	for _, key := range []string{"roles.spec-draft-row", "storage.missing"} {
		state, record, err := check(key)
		if state != "not found" || record != nil || err != nil {
			t.Errorf("%s = %q, %v, %v, want not found", key, state, record, err)
		}
	}
	// No root reads no code, not the current directory (this package declares
	// (*roleWatch).touch too).
	if state, record, err := SkipCodeNames("", inner)("watch.touch"); state != "not found" || record != nil || err != nil {
		t.Errorf("watch.touch with no root = %q, %v, %v, want not found", state, record, err)
	}
}

// TestSkipCodeNamesKeepsAFoundRecord guards that a key adj finds is passed
// through and the code is not read for it (S993).
// ork:passes-on-base
func TestSkipCodeNamesKeepsAFoundRecord(t *testing.T) {
	want := &adjcli.Record{ID: 7, Key: "watch.touch", Status: "decided", Title: "A key named like a method"}
	inner := func(string) (string, *adjcli.Record, error) { return "decided", want, nil }
	root := filepath.Join(t.TempDir(), "missing")
	state, record, err := SkipCodeNames(root, inner)("watch.touch")
	if state != "decided" || record != want || err != nil {
		t.Errorf("watch.touch = %q, %v, %v, want the decided record", state, record, err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("root was created or read: %v", err)
	}
	// A found record is passed through even when the code holds the symbol.
	state, record, err = SkipCodeNames(codeNameRoot(t), inner)("watch.touch")
	if state != "decided" || record != want || err != nil {
		t.Errorf("watch.touch with the symbol = %q, %v, %v, want the decided record", state, record, err)
	}
	// An error from adj is passed through, not replaced by ErrCodeName.
	down := errors.New("adj: down")
	failing := func(string) (string, *adjcli.Record, error) { return "", nil, down }
	if _, _, err := SkipCodeNames(codeNameRoot(t), failing)("watch.touch"); err != down {
		t.Errorf("watch.touch with adj down = %v, want %v", err, down)
	}
}

// TestSkipCodeNamesDropsAJSMemberAccess guards that a cited JavaScript member
// access the project holds is left out when adj does not find it, and that a
// missing key is still listed (S1294, adj 1333).
func TestSkipCodeNamesDropsAJSMemberAccess(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "dash.js"), []byte("isDay(state.from);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	inner := func(string) (string, *adjcli.Record, error) { return "not found", nil, nil }
	check := SkipCodeNames(root, inner)
	if _, record, err := check("state.from"); !errors.Is(err, ErrCodeName) || record != nil {
		t.Errorf("state.from = %v, %v, want ErrCodeName", record, err)
	}
	for _, key := range []string{"state.to", "storage.missing-key"} {
		state, record, err := check(key)
		if state != "not found" || record != nil || err != nil {
			t.Errorf("%s = %q, %v, %v, want not found", key, state, record, err)
		}
	}
	// A record adj finds under the key is passed through unchanged.
	want := &adjcli.Record{ID: 9, Key: "state.from", Status: "decided", Title: "A field read by the dashboard"}
	found := func(string) (string, *adjcli.Record, error) { return "decided", want, nil }
	if state, record, err := SkipCodeNames(root, found)("state.from"); state != "decided" || record != want || err != nil {
		t.Errorf("state.from with an adj record = %q, %v, %v, want the decided record", state, record, err)
	}
}

// TestSkipConfigKeysDropsAnUnrecordedConfigKey guards that a cited name adj
// does not find but slicer config knows is dropped, while a missing key and
// pass-through cases are unchanged (S1518, adj 1495).
func TestSkipConfigKeysDropsAnUnrecordedConfigKey(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(t.TempDir(), "slicer")
	logFile := filepath.Join(t.TempDir(), "config-calls.log")
	script := "#!/bin/sh\necho \"$1 $2\" >> '" + logFile + "'\nif [ \"$1\" = config ] && [ \"$2\" = id.prefix ]; then echo '{\"value\":\"S\"}'; exit 0; fi\nexit 2\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sc := slicercli.Client{Bin: bin}
	configCalls := func() int {
		data, err := os.ReadFile(logFile)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "\n")
	}
	inner := func(string) (string, *adjcli.Record, error) { return "not found", nil, nil }
	check := SkipConfigKeys(context.Background(), sc, root, inner)
	if _, record, err := check("id.prefix"); !errors.Is(err, ErrCodeName) || record != nil {
		t.Errorf("id.prefix = %v, %v, want ErrCodeName", record, err)
	}
	if state, record, err := check("storage.missing-key"); state != "not found" || record != nil || err != nil {
		t.Errorf("storage.missing-key = %q, %v, %v, want not found", state, record, err)
	}
	// Found record and adj error pass through without a slicer config call.
	want := &adjcli.Record{ID: 7, Key: "id.prefix", Status: "decided", Title: "Found"}
	found := func(string) (string, *adjcli.Record, error) { return "decided", want, nil }
	before := configCalls()
	if state, record, err := SkipConfigKeys(context.Background(), sc, root, found)("id.prefix"); state != "decided" || record != want || err != nil {
		t.Errorf("found record = %q, %v, %v, want the decided record", state, record, err)
	}
	if got := configCalls(); got != before {
		t.Errorf("found record made %d config call(s), want 0", got-before)
	}
	down := errors.New("adj: down")
	failing := func(string) (string, *adjcli.Record, error) { return "", nil, down }
	before = configCalls()
	if _, _, err := SkipConfigKeys(context.Background(), sc, root, failing)("id.prefix"); err != down {
		t.Errorf("adj error = %v, want %v", err, down)
	}
	if got := configCalls(); got != before {
		t.Errorf("adj error made %d config call(s), want 0", got-before)
	}
}

// TestSkipUnknownAreasDropsAnUnknownArea guards that a cited name adj does
// not find is dropped when no recorded adj key shares its first part, while
// a missing key in a known area stays listed (S1852, adj 1590).
func TestSkipUnknownAreasDropsAnUnknownArea(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(t.TempDir(), "adj")
	logFile := filepath.Join(t.TempDir(), "list-calls.log")
	script := "#!/bin/sh\necho \"$1\" >> '" + logFile + "'\nif [ \"$1\" = list ]; then echo '{\"records\":[{\"id\":1,\"key\":\"storage.engine\",\"status\":\"decided\"},{\"id\":2,\"key\":\"cli.json\",\"status\":\"open\"},{\"id\":3,\"status\":\"open\"}]}'; exit 0; fi\nexit 2\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ac := adjcli.Client{Bin: bin}
	listCalls := func() int {
		data, err := os.ReadFile(logFile)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "\n")
	}
	inner := func(string) (string, *adjcli.Record, error) { return "not found", nil, nil }
	check := SkipUnknownAreas(context.Background(), ac, root, inner)
	for _, key := range []string{"json.dumps", "big.name", "broken.name", "dumps.storage"} {
		if _, record, err := check(key); !errors.Is(err, ErrCodeName) || record != nil {
			t.Errorf("%s = %v, %v, want ErrCodeName", key, record, err)
		}
	}
	for _, key := range []string{"storage.missing-key", "cli.missing"} {
		if state, record, err := check(key); state != "not found" || record != nil || err != nil {
			t.Errorf("%s = %q, %v, %v, want not found", key, state, record, err)
		}
	}
	if got := listCalls(); got != 1 {
		t.Errorf("several names made %d adj list call(s), want 1", got)
	}
	// Found record and adj error pass through without an adj list call.
	want := &adjcli.Record{ID: 7, Key: "storage.engine", Status: "decided", Title: "Found"}
	found := func(string) (string, *adjcli.Record, error) { return "decided", want, nil }
	before := listCalls()
	if state, record, err := SkipUnknownAreas(context.Background(), ac, root, found)("storage.engine"); state != "decided" || record != want || err != nil {
		t.Errorf("found record = %q, %v, %v, want the decided record", state, record, err)
	}
	if got := listCalls(); got != before {
		t.Errorf("found record made %d adj list call(s), want 0", got-before)
	}
	down := errors.New("adj: down")
	failing := func(string) (string, *adjcli.Record, error) { return "", nil, down }
	before = listCalls()
	if _, _, err := SkipUnknownAreas(context.Background(), ac, root, failing)("storage.engine"); err != down {
		t.Errorf("adj error = %v, want %v", err, down)
	}
	if got := listCalls(); got != before {
		t.Errorf("adj error made %d adj list call(s), want 0", got-before)
	}
}

// TestSkipUnknownAreasKeepsNamesWithoutAreas guards that when adj list fails
// or no record has a key, a name adj does not find stays listed (S1852).
func TestSkipUnknownAreasKeepsNamesWithoutAreas(t *testing.T) {
	root := t.TempDir()
	inner := func(string) (string, *adjcli.Record, error) { return "not found", nil, nil }
	bin := filepath.Join(t.TempDir(), "adj-failing")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	check := SkipUnknownAreas(context.Background(), adjcli.Client{Bin: bin}, root, inner)
	if state, record, err := check("json.dumps"); state != "not found" || record != nil || err != nil {
		t.Errorf("failing adj list: json.dumps = %q, %v, %v, want not found", state, record, err)
	}
	bin = filepath.Join(t.TempDir(), "adj-empty")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho '{\"records\":[{\"id\":1,\"status\":\"open\"}]}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	check = SkipUnknownAreas(context.Background(), adjcli.Client{Bin: bin}, root, inner)
	if state, record, err := check("json.dumps"); state != "not found" || record != nil || err != nil {
		t.Errorf("no keyed record: json.dumps = %q, %v, %v, want not found", state, record, err)
	}
}

func TestSpecCitedDecisionsLeavesOutCodeNames(t *testing.T) {
	root := codeNameRoot(t)
	found := &adjcli.Record{ID: 12, Key: "roles.helper-bound", Status: "decided", Title: "How is helper output bounded?"}
	inner, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{"roles.helper-bound": found})
	raw := citeKeysSliceWith(t, slicercli.Section{Heading: "Implement", Body: "call `watch.touch` and see `roles.helper-bound`"})
	sec := SpecCitedDecisions(raw, SkipCodeNames(root, inner), show)
	if sec == nil || !strings.Contains(sec.Body, "- adj 12 (key roles.helper-bound, decided):") {
		t.Fatalf("section lacks adj 12: %+v", sec)
	}
	if strings.Contains(sec.Body, "watch.touch") {
		t.Errorf("section lists the code name watch.touch:\n%s", sec.Body)
	}
	sec = SpecCitedDecisions(raw, inner, show)
	if sec == nil || !strings.Contains(sec.Body, "- watch.touch: not found") {
		t.Errorf("bare check lost watch.touch: %+v", sec)
	}
}

// TestSpecCitedDecisionsShowsTheChosenOption verifies that the spec briefs
// show the chosen option of a decided record in the Cited decisions lines
// (S1390, adj 1002, brief-line).
func TestSpecCitedDecisionsShowsTheChosenOption(t *testing.T) {
	check, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSlice(t, citeKeysWhy), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	want := "- adj 12 (key changelog.correct-entry, decided: Edit the entry in place): Corrections edit the entry"
	if !strings.Contains(sec.Body, want) {
		t.Errorf("body lacks %q:\n%s", want, sec.Body)
	}
	if strings.Contains(sec.Body, "One file per slice") {
		t.Errorf("body holds rationale: %s", sec.Body)
	}
	if strings.Contains(sec.Body, "Rationale:") {
		t.Errorf("body holds rationale header: %s", sec.Body)
	}
}

// TestSpecCitedDecisionsCutsALongDecision verifies that long decisions are
// truncated to 200 runes with "..." appended (S1390, adj 1002, brief-line).
func TestSpecCitedDecisionsCutsALongDecision(t *testing.T) {
	check, show, _, _ := citeKeysFakes(nil)
	// A decision of "line one " + 300 "x" + "\nline two" gives a label of
	// the first line cut to 200 runes plus "...".
	var shown []int
	longShow := func(id int) (*adjcli.Record, error) {
		shown = append(shown, id)
		if id == 12 {
			return &adjcli.Record{
				ID: 12, Key: "changelog.correct-entry", Status: "decided",
				Title:    "Corrections edit the entry",
				Decision: "line one " + strings.Repeat("x", 300) + "\nline two",
			}, nil
		}
		return nil, errors.New("not found")
	}
	sec := SpecCitedDecisions(citeKeysSlice(t, citeKeysWhy), check, longShow)
	if sec == nil {
		t.Fatal("no section")
	}
	// The label should be "line one " + 191 "x" + "...".
	// 200 - len("line one ") = 200 - 9 = 191.
	wantLabel := "- adj 12 (key changelog.correct-entry, decided: line one " + strings.Repeat("x", 191) + "...): Corrections edit the entry"
	if !strings.Contains(sec.Body, wantLabel) {
		t.Errorf("body lacks %q:\n%s", wantLabel, sec.Body)
	}
	if strings.Contains(sec.Body, "line two") {
		t.Errorf("body holds second line: %s", sec.Body)
	}
	// Open record with Decision: line stays as open (no decision label).
	var checked []string
	openCheck := func(key string) (string, *adjcli.Record, error) {
		checked = append(checked, key)
		if key == "storage.missing-key" {
			return "open", &adjcli.Record{ID: 99, Key: "storage.missing-key", Status: "open", Title: "A missing key", Decision: "Will decide later"}, nil
		}
		return "not found", nil, nil
	}
	sec = SpecCitedDecisions(citeKeysSlice(t, "citation of `storage.missing-key`"), openCheck, show)
	if sec == nil {
		t.Fatal("no section")
	}
	// Open records keep the original format: no decision label.
	if !strings.Contains(sec.Body, "- adj 99 (key storage.missing-key, open): A missing key") {
		t.Errorf("open line changed: %s", sec.Body)
	}
	if strings.Contains(sec.Body, "Will decide later") {
		t.Errorf("open record shows decision: %s", sec.Body)
	}
	// A short decision of two lines shows only its first line.
	twoLines := &adjcli.Record{ID: 30, Key: "storage.two-lines", Status: "decided", Title: "Two lines", Decision: "  first line\nsecond line\n"}
	twoCheck, _, _, _ := citeKeysFakes(map[string]*adjcli.Record{"storage.two-lines": twoLines})
	sec = SpecCitedDecisions(citeKeysSlice(t, "citation of `storage.two-lines`"), twoCheck, show)
	if sec == nil {
		t.Fatal("no section")
	}
	if want := "- adj 30 (key storage.two-lines, decided: first line): Two lines"; !strings.Contains(sec.Body, want) {
		t.Errorf("body lacks %q:\n%s", want, sec.Body)
	}
	if strings.Contains(sec.Body, "second line") {
		t.Errorf("body holds the second line: %s", sec.Body)
	}
}

// TestSpecCitedDecisionsMergeFillsTheDecision verifies that a record read by
// number with no decision takes the decision of the same record read by key
// (S1390, adj 1002, Implement step 2).
func TestSpecCitedDecisionsMergeFillsTheDecision(t *testing.T) {
	check, _, _, _ := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	bare := func(id int) (*adjcli.Record, error) {
		return &adjcli.Record{ID: id, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry"}, nil
	}
	sec := SpecCitedDecisions(citeKeysSlice(t, "adj 12 and `changelog.correct-entry`"), check, bare)
	if sec == nil {
		t.Fatal("no section")
	}
	want := "- adj 12 (key changelog.correct-entry, decided: Edit the entry in place): Corrections edit the entry"
	if !strings.Contains(sec.Body, want) {
		t.Errorf("body lacks %q:\n%s", want, sec.Body)
	}
}

// TestAPISpecLinesOmitTheDecision is a guard that ork api spec (not the
// briefs) prints lines without the decision (S1390, adj 1002).
func TestAPISpecLinesOmitTheDecision(t *testing.T) {
	check, show, _, _ := citeKeysFakes(nil)
	raw := citeKeysSlice(t, citeKeysWhy)
	text, err := SpecText("", raw, check, show)
	if err != nil {
		t.Fatal(err)
	}
	want := "- adj 12 (key changelog.correct-entry, decided): Corrections edit the entry"
	if !strings.Contains(text, want) {
		t.Errorf("SpecText lacks %q:\n%s", want, text)
	}
	view, err := SpecViewOf(raw, check, show)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"keys":[{"id":12,`) {
		t.Fatalf("SpecView JSON lacks the adj 12 key: %s", b)
	}
	if strings.Contains(string(b), `"decision"`) {
		t.Errorf("SpecView JSON holds a decision key: %s", b)
	}
	if strings.Contains(string(b), "Edit the entry in place") {
		t.Errorf("SpecView JSON holds the decision text: %s", b)
	}
}

// TestOutsideCodeSpans verifies that outsideCodeSpans blanks code span text
// and keeps the rest, so decisionIDs(outsideCodeSpans(X)) gives the correct ids
// (S1061, adj 989).
func TestOutsideCodeSpans(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		wantIDs    []string
	}{
		{"citedOutsideBacktick", "see adj 12 and `adj 46`", []string{"12"}},
		{"backtickedDiff", "diff `+*proposed* (adj 47)` here", nil},
		{"doubleBacktickSpan", "``a ` adj 46``, adj 7", []string{"7"}},
		{"unclosedBacktick", "an odd ` adj 46 tick", []string{"46"}},
		{"fencedBlock", "```\nadj 46\n```\nadj 8", []string{"8"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := decisionIDs(outsideCodeSpans(tc.text))
			if !slices.Equal(got, tc.wantIDs) {
				t.Errorf("decisionIDs(outsideCodeSpans(%q)) = %v, want %v", tc.text, got, tc.wantIDs)
			}
		})
	}
	// outsideCodeSpans keeps line breaks: returned text has same number of \n.
	got := outsideCodeSpans("line1\nline2\nline3")
	if got != "line1\nline2\nline3" {
		t.Errorf("outsideCodeSpans kept line breaks = %q, want %q", got, "line1\nline2\nline3")
	}
	in := "see `adj 46`\nadj 7"
	got = outsideCodeSpans(in)
	if want := "see " + strings.Repeat(" ", len("`adj 46`")) + "\nadj 7"; got != want {
		t.Errorf("outsideCodeSpans(%q) = %q, want %q", in, got, want)
	}
	for _, in := range []string{"a `x`\nb", "``a ` adj 46``, adj 7\n", "```\nadj 46\n```\nadj 8", "an odd ` adj 46 tick\n\n"} {
		if got, want := strings.Count(outsideCodeSpans(in), "\n"), strings.Count(in, "\n"); got != want {
			t.Errorf("outsideCodeSpans(%q) has %d line breaks, want %d", in, got, want)
		}
	}
}

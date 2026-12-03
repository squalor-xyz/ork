// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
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
	for _, key := range []string{"e.stop", "z.go", "a.go", "spec-draft.md", "notes.txt", "x.yaml"} {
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
			return &adjcli.Record{ID: 12, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry"}, nil
		}
		return nil, errors.New("not found")
	}
	return check, show, checked, shown
}

var citeKeysEntry = &adjcli.Record{ID: 12, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry"}

const citeKeysWhy = "decision 2026-11-17 (adj 12, `changelog.correct-entry`). Calls `e.stop`, files `z.go` and `spec-draft.md`, method `spec.check`, missing `storage.missing-key`."

func TestSpecCitedDecisionsSkipsCodeNames(t *testing.T) {
	check, show, checked, shown := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": citeKeysEntry})
	sec := SpecCitedDecisions(citeKeysSlice(t, citeKeysWhy), check, show)
	if sec == nil {
		t.Fatal("no section")
	}
	for _, want := range []string{"- adj 12 (key changelog.correct-entry, decided)", "- storage.missing-key: not found"} {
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

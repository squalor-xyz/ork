// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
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
	t.Helper()
	raw, err := json.Marshal(slicercli.Detail{
		Item:  slicercli.Item{ID: "S1", Title: "One"},
		Slice: &slicercli.Spec{ID: "S1", Title: "One", Sections: []slicercli.Section{{Heading: "Why", Body: why}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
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

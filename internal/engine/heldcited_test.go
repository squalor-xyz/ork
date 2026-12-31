// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// TestHeldCitedLines checks S982 citation extraction and quote exclusions.
func TestHeldCitedLines(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ids        []int
		keys       []string
	}{
		{"held", "Held: this slice waits on the adj question filed for it (`a.key`).", nil, []string{"a.key"}},
		{"waits", "This slice waits on adj 12.", []int{12}, nil},
		{"blocked", "Blocked on adj 7 and `b.key`.", []int{7}, []string{"b.key"}},
		{"ordinary", "Keep `a.key` as it is.", nil, nil},
		{"withheld", "The record was withheld (adj 12).", nil, nil},
		{"quote", "Replace `held on adj 12` with `done`.", nil, nil},
		{"case-and-space", "BLOCKED\tON adj 7.", []int{7}, nil},
		{"unique-sorted", "Held: adj 12, adj 7, adj 12 and `b.key`, adj a.key, `b.key`.", []int{12, 7}, []string{"a.key", "b.key"}},
		{"no-citation", "Held until tomorrow.", nil, nil},
		{"ordinary verb", "Add the field with the comment: proposed (this slice; adj 1034): the slots held now, as admission counts them.", nil, nil},
		{"ordinary until", "The lock stays held until the landing ends (adj 605).", nil, nil},
		{"held on key", "Held on `a.key`.", nil, []string{"a.key"}},
		{"step is held", "This step is held until the owner answers adj 12.", []int{12}, nil},
		{"held for the adj", "Held for the adj 7 answer.", []int{7}, nil},
		{"starts anchor", `After the paragraph that starts "held on adj 7 (S1)", add: "x."`, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want []proposedCite
			if len(tc.ids)+len(tc.keys) > 0 {
				want = []proposedCite{{path: "S1 Implement", text: tc.text, ids: tc.ids, keys: tc.keys}}
			}
			if got := heldCitedLines([]decisionLine{{path: "S1 Implement", text: tc.text}}); !reflect.DeepEqual(got, want) {
				t.Fatalf("heldCitedLines = %+v, want %+v", got, want)
			}
		})
	}
}

// TestSpecCitedDecisionsFlagsHeldOnADecidedKey checks S982 output wiring.
func TestSpecCitedDecisionsFlagsHeldOnADecidedKey(t *testing.T) {
	const line = "Held: this slice waits on the adj question filed for it (`changelog.correct-entry`)."
	const flag = "Held text cites decided adj 12 (key changelog.correct-entry) in S1 Implement: " + line
	for _, tc := range []struct {
		name, status, heading string
		want                  []string
	}{
		{"decided", "decided", "Implement", []string{flag}},
		{"open", "open", "Implement", nil},
		{"why", "decided", "Why", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := *citeKeysEntry
			record.Status = tc.status
			check, show, _, _ := citeKeysFakes(map[string]*adjcli.Record{"changelog.correct-entry": &record})
			raw := citeKeysSliceWith(t, slicercli.Section{Heading: tc.heading, Body: line})
			view, err := SpecViewOf(raw, check, show)
			if err != nil || !slices.Equal(view.ProposedDecided, tc.want) {
				t.Fatalf("flags = %q, want %q; error %v", view.ProposedDecided, tc.want, err)
			}
			sec := SpecCitedDecisions(raw, check, show)
			if sec == nil || strings.Contains(sec.Body, "- "+flag) != (len(tc.want) > 0) {
				t.Fatalf("held section = %+v, want flags %q", sec, tc.want)
			}
		})
	}
}

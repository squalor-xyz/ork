// SPDX-License-Identifier: GPL-3.0-or-later

package slicercli

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
)

func TestRelayRules(t *testing.T) {
	c, fake := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show", "--json", "--root", root},
		Stdout: `{"relay_roles":"# Relay roles","rows":[{"id":"r1"}],"rules":[{"id":"u1","text":"A reviewer never wrote code."},{"id":"u10","text":"A slice that touches the UI also runs the UI pass row (r14) in parallel."}]}`})
	rules, err := c.RelayRules(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Rule{{ID: "u1", Text: "A reviewer never wrote code."}, {ID: "u10", Text: "A slice that touches the UI also runs the UI pass row (r14) in parallel."}}
	if !reflect.DeepEqual(rules, want) {
		t.Fatalf("rules %+v, want %+v", rules, want)
	}
	if got := fake.CallsTo("slicer")[0].Args; !reflect.DeepEqual(got, []string{"relay-roles", "show", "--json", "--root", root}) {
		t.Fatalf("args %v", got)
	}
}

func TestRelayMatrixReadsShowJSON(t *testing.T) {
	const show = `{"relay_roles":"# Relay roles\n\n| ID | Role |\n","rows":[` +
		`{"id":"r3","role":"implementer","when":{"size":[],"sliver":null},"agent":"Claude Code","vendor":"Claude","model":"sonnet","reasoning":"high","note":"stand-in"},` +
		`{"id":"r6","role":"gate","agent":"Codex","vendor":"OpenAI","model":"gpt","reasoning":"medium","note":""}],` +
		`"rules":[{"id":"u1","text":"A reviewer never wrote code."}]}`
	c, fake := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show", "--json", "--root", root}, Stdout: show})
	got, err := c.RelayMatrix(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	want := &Matrix{
		Markdown: "# Relay roles\n\n| ID | Role |\n",
		Rows: []Row{
			// The row's conditions are kept as slicer printed them (S261); a row
			// with none has no When.
			{ID: "r3", Role: "implementer", When: json.RawMessage(`{"size":[],"sliver":null}`), Agent: "Claude Code", Vendor: "Claude", Model: "sonnet", Reasoning: "high", Note: "stand-in"},
			{ID: "r6", Role: "gate", Agent: "Codex", Vendor: "OpenAI", Model: "gpt", Reasoning: "medium"},
		},
		Rules: []Rule{{ID: "u1", Text: "A reviewer never wrote code."}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("matrix %+v, want %+v", got, want)
	}
	calls := fake.CallsTo("slicer")
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, []string{"relay-roles", "show", "--json", "--root", root}) {
		t.Fatalf("calls %+v", calls)
	}
}

func TestRelayMatrixErrorKeepsSlicersMessage(t *testing.T) {
	c, _ := client(t, clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show", "--json", "--root", root}, Exit: 2,
		Stdout: `{"error":{"code":"usage","message":"matrix unreadable"}}`})
	got, err := c.RelayMatrix(context.Background(), root)
	if got != nil || err == nil || !strings.Contains(err.Error(), "matrix unreadable") {
		t.Fatalf("got %+v, err %v; want no matrix and slicer's message", got, err)
	}
}

func TestUIPassRowID(t *testing.T) {
	for name, tc := range map[string]struct {
		rules []Rule
		want  string
	}{
		"u10 today":      {[]Rule{{ID: "u9", Text: "no"}, {ID: "u10", Text: "A slice that touches the UI also runs the UI pass row (r14) in parallel with the reviewer."}}, "r14"},
		"another number": {[]Rule{{ID: "u11", Text: "The UI pass row (r203) runs beside the reviewer."}}, "r203"},
		"no rule":        {[]Rule{{ID: "u1", Text: "A reviewer never wrote code."}}, ""},
		"row not named":  {[]Rule{{ID: "u10", Text: "The UI pass row runs beside the reviewer."}}, ""},
		"other row":      {[]Rule{{ID: "u10", Text: "The gate row (r6) is separate. The reviewer row (r5)."}}, ""},
		"none":           {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := UIPassRowID(tc.rules); got != tc.want {
				t.Fatalf("UIPassRowID = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSpecCheckRowID(t *testing.T) {
	for name, tc := range map[string]struct {
		rules []Rule
		want  string
	}{
		"u11 today":     {[]Rule{{ID: "u10", Text: "The UI pass row (r14) runs beside the reviewer."}, {ID: "u11", Text: "The spec check before a wave runs the Spec check row (r16): one read-only pass."}}, "r16"},
		"another row":   {[]Rule{{ID: "u12", Text: "Spec check row (r203) runs first."}}, "r203"},
		"no rule":       {[]Rule{{ID: "u1", Text: "A reviewer never wrote code."}}, ""},
		"row not named": {[]Rule{{ID: "u11", Text: "The Spec check row runs before a wave."}}, ""},
		"ui rule only":  {[]Rule{{ID: "u10", Text: "The UI pass row (r14) runs beside the reviewer."}}, ""},
		"none":          {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := SpecCheckRowID(tc.rules); got != tc.want {
				t.Fatalf("SpecCheckRowID = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSpecCheckRowIDsListsEveryNamedRow(t *testing.T) {
	rules := []Rule{
		{ID: "u1", Text: "A reviewer never wrote code."},
		{ID: "u11", Text: "The spec check before a wave runs the Spec check row (r16): one read-only pass."},
		{ID: "u12", Text: "A fallback is the Spec check row (r24)."},
		{ID: "u13", Text: "Spec check row (r16) again."},
		{ID: "u14", Text: "Spec check row (r31) or, failing that, Spec check row (r32)."},
	}
	if got, want := SpecCheckRowIDs(rules), []string{"r16", "r24", "r31", "r32"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SpecCheckRowIDs = %q, want %q", got, want)
	}
	if got := SpecCheckRowID(rules); got != "r16" {
		t.Fatalf("SpecCheckRowID = %q, want r16", got)
	}
	if got := SpecCheckRowIDs([]Rule{{ID: "u1", Text: "The Spec check row runs."}}); len(got) != 0 {
		t.Fatalf("SpecCheckRowIDs with no named row = %q", got)
	}
}

func TestSpecDraftRowIDs(t *testing.T) {
	rules := []Rule{
		{ID: "u1", Text: "A reviewer never wrote code."},
		{ID: "u11", Text: "The spec check before a wave runs the Spec check row (r16): one read-only pass."},
		{ID: "u15", Text: "Spec drafting and carving run the Spec draft row (r24)."},
		{ID: "u16", Text: "A fallback is the Spec draft row (r31), then Spec draft row (r24) again."},
	}
	if got, want := SpecDraftRowIDs(rules), []string{"r24", "r31"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SpecDraftRowIDs = %q, want %q", got, want)
	}
	if got := SpecCheckRowIDs(rules); !reflect.DeepEqual(got, []string{"r16"}) {
		t.Fatalf("SpecCheckRowIDs = %q, want only the check row", got)
	}
	if got := SpecDraftRowIDs([]Rule{{ID: "u11", Text: "The Spec check row (r16) runs."}}); len(got) != 0 {
		t.Fatalf("SpecDraftRowIDs of a check rule = %q", got)
	}
}

func TestGateFixRowIDs(t *testing.T) {
	rules := []Rule{
		{ID: "u1", Text: "Fix-round gate row (r51): gates after a fix round (adj 1052)."},
		{ID: "u2", Text: "Fix-round gate row (r52)"},
		{ID: "u3", Text: "Fix-round gate row (r51) again."},
	}
	if got, want := GateFixRowIDs(rules), []string{"r51", "r52"}; !reflect.DeepEqual(got, want) {
		t.Errorf("GateFixRowIDs = %q, want %q", got, want)
	}
	if got := GateFixRowIDs([]Rule{{ID: "u10", Text: "A slice that touches the UI also runs the UI pass row (r14)."}}); len(got) != 0 {
		t.Errorf("GateFixRowIDs of a UI rule = %q, want none", got)
	}
}

func TestUIRowsSeparateDefaultsFromLocalClassification(t *testing.T) {
	rules := []Rule{{Text: "Local UI pass row (r36)."}, {Text: "UI pass row (r14), UI pass row (r40)."}, {Text: "UI pass row (r14)."}}
	if got, want := UIPassRowIDs(rules), []string{"r14", "r40"}; !reflect.DeepEqual(got, want) {
		t.Errorf("defaults %v, want %v", got, want)
	}
	if got, want := LocalUIPassRowIDs(rules), []string{"r36"}; !reflect.DeepEqual(got, want) {
		t.Errorf("local %v, want %v", got, want)
	}
}

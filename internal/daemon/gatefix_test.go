// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const gateFixRule = "Fix-round gate row (r51): gates after a fix round (adj 1052)."

var (
	gateOpus   = runrec.LineupEntry{Vendor: "claude", Model: "opus", Effort: "low"}
	gateSol    = runrec.LineupEntry{Vendor: "codex", Model: "gpt-6.1-sol", Effort: "medium"}
	gateSonnet = runrec.LineupEntry{Vendor: "claude", Model: "sonnet", Effort: "low"}
)

// gateFixPlan plans S1 with Gate rows r38 and r50 and a third Gate row r51 of
// agent r51Agent, under the given rule texts. params is the plan request.
func gateFixPlan(t *testing.T, r51Agent, params string, rules ...string) RunPlan {
	t.Helper()
	stubCommandsOnPATH(t, "claude", "codex")
	r51 := fmt.Sprintf(`{"id":"r51","agent":%q,"vendor":"Claude","model":"sonnet","reasoning":"low"}`, r51Agent)
	recommend := `{"roles":[` +
		`{"role":"implementer","row":` + matrixRow("r3", "sonnet", "high") + `,"alternatives":[]},` +
		`{"role":"reviewer","row":` + matrixRow("r5", "review", "medium") + `,"alternatives":[]},` +
		`{"role":"gate","row":` + matrixRow("r38", "opus", "low") + `,"alternatives":[{"id":"r50","agent":"Codex","vendor":"OpenAI","model":"gpt-6.1-sol","reasoning":"medium"},` + r51 + `]},` +
		`{"role":"architect","row":null,"alternatives":[],"selected_by":"unmatched"}]}`
	var rs []string
	for i, text := range rules {
		rs = append(rs, fmt.Sprintf(`{"id":"u%d","text":%q}`, i+1, text))
	}
	d, _, _ := runDaemon(t, nil,
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "show"}, Prefix: true, Stdout: `{"rows":[],"rules":[` + strings.Join(rs, ",") + `]}`},
		clitest.Route{Tool: "slicer", Args: []string{"relay-roles", "recommend"}, Prefix: true, Stdout: recommend})
	return launchPlan(t, d, params)
}

const gateFixParams = `{"project":"p","item":"S1"}`

func wantChain(t *testing.T, plan RunPlan, key string, want ...runrec.LineupEntry) {
	t.Helper()
	if !reflect.DeepEqual(plan.Lineup[key], want) {
		t.Errorf("%s chain %+v, want %+v", key, plan.Lineup[key], want)
	}
}

func wantNoFixChain(t *testing.T, plan RunPlan) {
	t.Helper()
	if got, ok := plan.Lineup["gate-fix"]; ok {
		t.Errorf("plan has a gate-fix chain: %+v", got)
	}
}

func TestPlanFixRoundGateRowLeavesTheGateChain(t *testing.T) {
	plan := gateFixPlan(t, "Claude Code", gateFixParams, gateFixRule)
	wantChain(t, plan, engine.RoleGate, gateOpus, gateSol)
	wantChain(t, plan, "gate-fix", gateSonnet)
	wantChain(t, plan, engine.RoleReviewer, runrec.LineupEntry{Vendor: "claude", Model: "review", Effort: "medium"})
	if _, ok := plan.Permissions["gate-fix"]; ok {
		t.Error("gate-fix has a permission of its own; the gate's applies")
	}
}

// With no rule that names a row, every Gate row is in the gate chain, as before.
//
// ork:passes-on-base
func TestPlanWithoutAFixRoundGateRule(t *testing.T) {
	plan := gateFixPlan(t, "Claude Code", gateFixParams, "A reviewer never wrote code.")
	wantChain(t, plan, engine.RoleGate, gateOpus, gateSol, gateSonnet)
	wantNoFixChain(t, plan)
}

// A row with no adapter is in no chain before this slice too.
//
// ork:passes-on-base
func TestPlanFixRoundGateRuleNamingARowWithNoAdapter(t *testing.T) {
	plan := gateFixPlan(t, "Acme Agent", gateFixParams, gateFixRule)
	wantChain(t, plan, engine.RoleGate, gateOpus, gateSol)
	wantNoFixChain(t, plan)
}

// A fix row that the matrix lists for the reviewer is not a reviewer fallback,
// and it is no gate-fix row either: only a Gate row is.
func TestPlanFixRoundGateRowIsNotAReviewerFallback(t *testing.T) {
	plan := uiPlan(t,
		[]string{matrixRow("r3", "sonnet", "high")},
		[]string{matrixRow("r5", "review", "medium"), matrixRow("r51", "sonnet", "low")},
		gateFixRule)
	review := runrec.LineupEntry{Vendor: "claude", Model: "review", Effort: "medium"}
	wantChain(t, plan, engine.RoleReviewer, review)
	wantChain(t, plan, engine.RoleGate, review)
	wantNoFixChain(t, plan)
}

func TestPlanFixRoundGateReviewerOverrideDropsTheFixRow(t *testing.T) {
	override := runrec.LineupEntry{Vendor: "codex", Model: "sol", Effort: "high"}
	plan := gateFixPlan(t, "Claude Code", `{"project":"p","item":"S1","lineup":{"reviewer":[{"vendor":"codex","model":"sol","effort":"high"}]}}`, gateFixRule)
	wantChain(t, plan, engine.RoleGate, override)
	wantNoFixChain(t, plan)

	kept := gateFixPlan(t, "Claude Code", `{"project":"p","item":"S1","lineup":{"implementer":[{"vendor":"codex","model":"sol","effort":"high"}]}}`, gateFixRule)
	wantChain(t, kept, "gate-fix", gateSonnet)
}

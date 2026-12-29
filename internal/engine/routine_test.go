// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1899 (adj 1270): with the project's auto-answer setting on, ork answers a
// question that a role marks routine and that recommends a keep option. The
// tests drive a run through a role's report, as kinds_test.go does.

// routineOptions is an owner block's options and recommendation. An untagged
// option is a keep option (S1881), so the recommended option 2 is keep.
const routineOptions = "Options:\n1. drop: remove it\n2. keep: keep one more release\nRecommend: 2 - nothing reads it yet"

// routineChange is the same block with the recommended option tagged [change].
const routineChange = "Options:\n1. [keep] drop: remove it\n2. [change] keep: keep one more release\nRecommend: 2 - nothing reads it yet"

// routineAnswer is the answer ork records for routineOptions.
const routineAnswer = "2 - keep"

// autoAnswerOn is a newHarness option that turns the setting on.
var autoAnswerOn = func(o *harnessOpts) {
	o.project = func(p *registry.Project) { p.AutoAnswer = true }
}

// ownerFindingBlock is an owner finding with the given tag ("owner" or "owner
// blocker"). Its block is options, then extra lines, indented under the tag.
func ownerFindingBlock(tag, options, extra string) string {
	return "- [" + tag + "] Drop the wire field?\n" + "  " + strings.ReplaceAll(options+extra, "\n", "\n  ")
}

// ownerQuestion is the block of an Owner needed section.
func ownerQuestion(options, extra string) string {
	return "Question: Drop the wire field?\n" + options + extra
}

// ownerNeeded is a reviewer report whose Owner needed section holds block.
func ownerNeeded(block string) string {
	return strings.Replace(cleanReview, "## Owner needed\n\nnone\n", "## Owner needed\n\n"+block+"\n", 1)
}

// reviewerAsksOnce makes the reviewer give report on its first round and a
// clean review afterwards.
func reviewerAsksOnce(report string) func(Request, int) (Result, error) {
	asked := false
	return func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer && !asked {
			asked = true
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: report}, nil
		}
		return Result{}, nil
	}
}

// checkRoutineAnswer checks a run that ork answered once: the reviewer ran
// again with the answer in its brief, and the record holds the answer as ork's.
func checkRoutineAnswer(t *testing.T, h *harness, rec runrec.Record) {
	t.Helper()
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "reviewer-1", "gate-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if brief := h.runner.requests()[2].Brief; !strings.Contains(brief, "\n"+routineAnswer+"\n") {
		t.Errorf("the next brief lacks the answer:\n%s", brief)
	}
	if len(rec.Questions) != 1 || rec.Questions[0].Answer != routineAnswer || rec.Questions[0].AnsweredBy != runrec.AnsweredByOrk || rec.Pending != nil {
		t.Errorf("questions %+v, pending %+v", rec.Questions, rec.Pending)
	}
}

// A marked owner finding that recommends a keep option is answered by ork with
// no fix round, and the run lands with no owner answer.
func TestRoutineFindingAnsweredByOrk(t *testing.T) {
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.AutoAnswer = true; p.AutoLand = nil }
	})
	reviewerSays(h, review(ownerFindingBlock("owner", routineOptions, "\nRoutine: yes"), "nothing", "nothing", "nothing"))
	e := h.start()
	rec := requireState(t, e, runrec.StateCommitted)
	if len(rec.Findings) != 1 {
		t.Fatalf("findings %+v", rec.Findings)
	}
	if f := rec.Findings[0]; f.Answer != routineAnswer || f.AnsweredBy != runrec.AnsweredByOrk || f.AnsweredAt.IsZero() || f.FixRound != 0 {
		t.Errorf("finding %+v", f)
	}
	// The last round is the finish step a landed run runs as the implementer. No
	// fix round runs between the reviewer and the gate.
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "gate-1", "implementer-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("role rounds %v, want %v", got, want)
	}
	if brief := h.runner.requests()[3].Brief; !strings.Contains(brief, "## Finish step") {
		t.Errorf("the last round is not the finish step:\n%s", brief)
	}
}

// A marked role question and a marked blocker each resume the role in the same
// Run call, with the answer in the next brief.
func TestRoutinePauseAnsweredByOrk(t *testing.T) {
	t.Run("role question", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, "\nRoutine: yes")))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
	t.Run("blocker finding", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		reviewerSays(h, review(ownerFindingBlock("owner blocker", routineOptions, "\nRoutine: yes"), "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
}

// Each of these is left for the owner, both as a finding and as a pause: the
// setting is off, the question has no mark or a mark of no, its recommendation
// is a change, or it has a decision key. A blocker with no options pauses too.
// ork:passes-on-base (it asserts that nothing is answered, which holds before the
// auto-answer code exists).
func TestRoutineQuestionStaysWithOwner(t *testing.T) {
	for _, tc := range []struct {
		name, options, extra string
		setting              bool
	}{
		{"setting off", routineOptions, "\nRoutine: yes", false},
		{"no mark", routineOptions, "", true},
		{"Routine: no", routineOptions, "\nRoutine: no", true},
		{"a change recommendation", routineChange, "\nRoutine: yes", true},
		{"a decision key", routineOptions, "\nRoutine: yes\nDecision key: wire.old-field", true},
	} {
		setting := func(o *harnessOpts) {
			o.project = func(p *registry.Project) { p.AutoAnswer = tc.setting }
		}
		t.Run(tc.name+", finding", func(t *testing.T) {
			h := newHarness(t, setting)
			reviewerSays(h, review(ownerFindingBlock("owner", tc.options, tc.extra), "nothing", "nothing", "nothing"))
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Findings) != 1 || rec.Findings[0].Answer != "" || rec.Findings[0].AnsweredBy != "" {
				t.Errorf("findings %+v", rec.Findings)
			}
		})
		t.Run(tc.name+", pause", func(t *testing.T) {
			h := newHarness(t, setting)
			h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(tc.options, tc.extra)))
			rec := requireState(t, h.start(), runrec.StatePaused)
			if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion || len(rec.Questions) != 1 || rec.Questions[0].Answer != "" || rec.Questions[0].AnsweredBy != "" {
				t.Errorf("pending %+v, questions %+v", rec.Pending, rec.Questions)
			}
		})
	}

	t.Run("blocker with no options, pause", func(t *testing.T) {
		h := newHarness(t, autoAnswerOn)
		reviewerSays(h, review("- [owner blocker] Drop the wire field?\n  Routine: yes", "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StatePaused)
		for _, q := range rec.Questions {
			if q.AnsweredBy != "" || q.Answer != "" {
				t.Errorf("a blocker with no options was answered: %+v", q)
			}
		}
	})
}

// ork answers a role's routine question once in a round: when the resumed role
// asks a second marked question in the same round, the run pauses for the owner.
func TestRoutineAnswerOncePerRoleAndRound(t *testing.T) {
	h := newHarness(t, autoAnswerOn)
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: ownerNeeded(ownerQuestion(routineOptions, "\nRoutine: yes"))}, nil
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if got, want := h.runner.roles(), []string{"implementer-1", "reviewer-1", "reviewer-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v", got, want)
	}
	if len(rec.Questions) != 2 || rec.Questions[0].AnsweredBy != runrec.AnsweredByOrk || rec.Questions[1].Answer != "" || rec.Questions[1].AnsweredBy != "" {
		t.Errorf("questions %+v", rec.Questions)
	}
	if rec.Pending == nil || rec.Pending.Kind != runrec.PendingQuestion {
		t.Errorf("pending %+v", rec.Pending)
	}
}

// A routine question queued behind a sibling's owner question is answered by
// ork once it becomes the pause, so the run never waits on it (S1899).
func TestRoutineQueuedQuestionAnsweredByOrk(t *testing.T) {
	h := newHarness(t, autoAnswerOn, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			return []clitest.Route{{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: uiSliceJSON(tuiFiles)}}
		}
	})
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "claude", Model: "opus", Effort: "medium"}}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role != RoleReviewer && req.Role != RoleUI {
			return Result{}, nil
		}
		if strings.Contains(req.Brief, "Owner answer") {
			return Result{}, nil
		}
		if req.Role == RoleReviewer {
			return Result{Exit: ExitOK, Session: "sess-reviewer", Report: strings.Replace(cleanReview, "none", queuedQuestion("question-reviewer"), 1)}, nil
		}
		// The UI pass asks once the reviewer's owner question has paused the run,
		// so its routine question is queued behind that pause.
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if e.Snapshot().State == runrec.StatePaused {
				break
			}
		}
		return Result{Exit: ExitOK, Session: "sess-ui", Report: strings.Replace(cleanReview, "none", queuedQuestion("question-ui")+"\nRoutine: yes", 1)}, nil
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, e, runrec.StatePaused)
	if rec.Pending == nil || rec.Pending.Role != RoleReviewer || len(rec.QueuedQuestions) != 1 {
		t.Fatalf("pending %+v queue %+v, want the reviewer's pause with the UI question queued", rec.Pending, rec.QueuedQuestions)
	}
	if err := e.Answer(context.Background(), "answer-reviewer"); err != nil {
		t.Fatal(err)
	}
	rec = requireState(t, e, runrec.StateAwaitingApproval)
	for _, q := range rec.Questions {
		switch q.Role {
		case RoleReviewer:
			if q.AnsweredBy != "" || q.Answer != "answer-reviewer" {
				t.Errorf("owner question: %+v", q)
			}
		case RoleUI:
			if q.AnsweredBy != runrec.AnsweredByOrk || q.Answer != "1 - stdlib" {
				t.Errorf("queued routine question: %+v, want ork's answer 1 - stdlib", q)
			}
		}
	}
}

// S2142 (adj 1410, 1451, 1456, 1460): the project's auto_answer_routine setting
// lets ork answer a question that a role marks routine, when the decision key is
// not in a major area; a keyed answer is filed in adj as ork's own.

// routineKey is the decision key of the keyed routine questions below.
const routineKey = "wire.old-field"

// autoRoutineOn turns on the routine setting of a project that does not use adj.
var autoRoutineOn = func(o *harnessOpts) {
	o.project = func(p *registry.Project) { p.AutoAnswerRoutine = true }
}

// routineAdjRoutes answers the adj calls of a keyed routine answer in the main
// checkout P. The key is found in state: "not found", "decided", "open" or
// "closed"; "failed" makes its check fail. ask files record 7, and decide succeeds.
func routineAdjRoutes(state string) func(P, W string) []clitest.Route {
	return func(P, W string) []clitest.Route {
		routes := []clitest.Route{{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v1","version":1}`}}
		if state == "failed" {
			return append(routes, clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Exit: 1, Stderr: "adj: no store"})
		}
		found := `{}`
		if state != "not found" {
			found = fmt.Sprintf(`{%q:[{"id":7,"key":%q}]}`, state, routineKey)
		}
		return append(routes,
			clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: found},
			clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "7\n"},
			clitest.Route{Tool: "adj", Args: []string{"decide"}, Prefix: true})
	}
}

// routineHarness is a harness whose project has the routine setting, and uses adj
// when adj is set. Its adj fake answers as routineAdjRoutes says for state.
func routineHarness(t *testing.T, adj bool, state string) *harness {
	t.Helper()
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.AutoAnswerRoutine = true; p.Adj = adj }
		o.routesFor = routineAdjRoutes(state)
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	return h
}

// routineAdjWrites lists the ask and decide calls the adj fake saw.
func routineAdjWrites(h *harness) [][]string {
	var out [][]string
	for _, c := range h.fake.CallsTo("adj") {
		if c.Args[0] == "ask" || c.Args[0] == "decide" {
			out = append(out, c.Args)
		}
	}
	return out
}

// routineArg is the value that follows flag in args, or empty.
func routineArg(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}

// routineMarked is the block tail of a marked question with a decision key.
func routineMarked(key string) string {
	if key == "" {
		return "\nRoutine: yes"
	}
	return "\nRoutine: yes\nDecision key: " + key
}

// A marked question is answered by ork whatever option it recommends, and a keyed
// one whose key is not major too: as a pause, and as a finding that a change
// answer sends to a fix round.
func TestRoutineSettingAnswersChangeAndKeyedQuestions(t *testing.T) {
	t.Run("pause, change recommendation", func(t *testing.T) {
		h := newHarness(t, autoRoutineOn)
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineChange, routineMarked(""))))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
	t.Run("pause, non-major key", func(t *testing.T) {
		h := routineHarness(t, true, "not found")
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, routineMarked(routineKey))))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
	})
	t.Run("finding, change recommendation", func(t *testing.T) {
		h := newHarness(t, autoRoutineOn)
		reviewerSays(h, review(ownerFindingBlock("owner", routineChange, routineMarked("")), "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		if len(rec.Findings) != 1 {
			t.Fatalf("findings %+v", rec.Findings)
		}
		if f := rec.Findings[0]; f.Answer != routineAnswer || f.AnsweredBy != runrec.AnsweredByOrk || f.FixRound == 0 {
			t.Errorf("finding %+v, want ork's change answer with a fix round", f)
		}
		if !slices.Contains(h.runner.roles(), "implementer-2") {
			t.Errorf("role rounds %v, want a fix round", h.runner.roles())
		}
	})
	t.Run("finding, non-major key", func(t *testing.T) {
		h := routineHarness(t, true, "not found")
		reviewerSays(h, review(ownerFindingBlock("owner", routineOptions, routineMarked(routineKey)), "nothing", "nothing", "nothing"))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		if len(rec.Findings) != 1 {
			t.Fatalf("findings %+v", rec.Findings)
		}
		if f := rec.Findings[0]; f.Answer != routineAnswer || f.AnsweredBy != runrec.AnsweredByOrk || f.FixRound != 0 {
			t.Errorf("finding %+v, want ork's keep answer and no fix round", f)
		}
	})
}

// A keyed routine answer is asked and decided in adj as ork's own, with the
// standing delegation in its rationale. A keyless answer writes nothing to adj.
func TestRoutineKeyedAnswerFiledInAdj(t *testing.T) {
	checkDecision := func(t *testing.T, h *harness) {
		t.Helper()
		writes := routineAdjWrites(h)
		if len(writes) != 2 || writes[0][0] != "ask" || writes[1][0] != "decide" {
			t.Fatalf("adj writes %q, want one ask then one decide", writes)
		}
		if got := routineArg(writes[0], "--key"); got != routineKey {
			t.Errorf("ask key %q, want %q", got, routineKey)
		}
		decide := writes[1]
		if decide[1] != "7" || routineArg(decide, "--text") != routineAnswer || routineArg(decide, "--by") != "ork-autopilot" {
			t.Errorf("decide %q, want record 7 answered %q by ork-autopilot", decide, routineAnswer)
		}
		if why := routineArg(decide, "--why"); !strings.Contains(why, "standing delegation") || !strings.Contains(why, "Drop the wire field?") {
			t.Errorf("rationale %q, want the delegation and the question's title", why)
		}
	}
	t.Run("pause", func(t *testing.T) {
		h := routineHarness(t, true, "not found")
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, routineMarked(routineKey))))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
		checkDecision(t, h)
	})
	t.Run("finding", func(t *testing.T) {
		h := routineHarness(t, true, "not found")
		reviewerSays(h, review(ownerFindingBlock("owner", routineOptions, routineMarked(routineKey)), "nothing", "nothing", "nothing"))
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkDecision(t, h)
	})
	t.Run("keyless", func(t *testing.T) {
		h := routineHarness(t, true, "not found")
		h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, routineMarked(""))))
		rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
		checkRoutineAnswer(t, h, rec)
		if writes := routineAdjWrites(h); len(writes) != 0 {
			t.Errorf("a keyless answer wrote to adj: %q", writes)
		}
	})
}

// S2142 (adj 1456): ork reads the key's state once and acts on that read. adj may
// report a record between the read and the answer, and ork then files nothing
// further: it asks and decides its own record, never the one it did not file.
func TestRoutineKeyedAnswerActsOnOneKeyRead(t *testing.T) {
	for _, later := range []string{"decided", "open"} {
		t.Run(later, func(t *testing.T) {
			h := newHarness(t, func(o *harnessOpts) {
				o.project = func(p *registry.Project) { p.AutoAnswerRoutine = true; p.Adj = true }
				o.routesFor = func(P, W string) []clitest.Route {
					return []clitest.Route{
						{Tool: "adj", Args: []string{"contract", "--json", "--root", P}, Stdout: `{"contract":"adj-json v1","version":1}`},
						{Tool: "adj", Args: []string{"check"}, Prefix: true, Seq: []clitest.Reply{
							{Stdout: `{}`},
							{Stdout: fmt.Sprintf(`{%q:[{"id":9,"key":%q}]}`, later, routineKey)},
						}},
						{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: "7\n"},
						{Tool: "adj", Args: []string{"decide"}, Prefix: true},
					}
				}
			})
			h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
			h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, routineMarked(routineKey))))
			requireState(t, h.start(), runrec.StateAwaitingApproval)
			writes := routineAdjWrites(h)
			if len(writes) != 2 || writes[0][0] != "ask" || writes[1][0] != "decide" || writes[1][1] != "7" {
				t.Fatalf("adj writes %q, want an ask, then a decide of record 7", writes)
			}
		})
	}
}

// Each of these stays with the owner, as a pause and as a finding: no mark, a key
// in a major area, a key adj holds as decided, open or closed, a keyed question
// with no adj, one with file_answers off, and one whose adj check fails. ork files
// nothing in adj, and the question no longer counts as routine.
// ork:passes-on-base (it asserts that nothing is answered, which holds before the routine code exists).
func TestRoutineSettingLeavesQuestionToOwner(t *testing.T) {
	type leave struct {
		name, key, state string
		mark, adj, files bool
	}
	cases := []leave{
		{name: "no mark", key: routineKey, state: "not found", adj: true, files: true},
		{name: "decided", key: routineKey, state: "decided", mark: true, adj: true, files: true},
		{name: "open", key: routineKey, state: "open", mark: true, adj: true, files: true},
		{name: "closed", key: routineKey, state: "closed", mark: true, adj: true, files: true},
		{name: "no adj", key: routineKey, state: "not found", mark: true, files: true},
		{name: "file_answers off", key: routineKey, state: "not found", mark: true, adj: true},
		{name: "failed adj call", key: routineKey, state: "failed", mark: true, adj: true, files: true},
	}
	for _, area := range []string{"stack", "release", "scope", "boundary", "vendor", "launch"} {
		cases = append(cases, leave{name: "major " + area, key: area + ".field", state: "not found", mark: true, adj: true, files: true})
	}
	for _, c := range cases {
		build := func() *harness {
			h := routineHarness(t, c.adj, c.state)
			if !c.files {
				h.deps.FileAnswers = func() bool { return false }
			}
			return h
		}
		tail := ""
		if c.mark {
			tail = routineMarked(c.key)
		} else {
			tail = "\nDecision key: " + c.key
		}
		t.Run(c.name+", pause", func(t *testing.T) {
			h := build()
			h.runner.script = reviewerAsksOnce(ownerNeeded(ownerQuestion(routineOptions, tail)))
			rec := requireState(t, h.start(), runrec.StatePaused)
			if rec.Questions[0].Answer != "" || rec.Questions[0].AnsweredBy != "" {
				t.Errorf("answered: %+v", rec.Questions[0])
			}
			if writes := routineAdjWrites(h); len(writes) != 0 {
				t.Errorf("adj writes %q, want none", writes)
			}
			if RoutineQuestion(h.cfg.Project, rec) {
				t.Errorf("the paused question still counts as routine")
			}
		})
		t.Run(c.name+", finding", func(t *testing.T) {
			h := build()
			reviewerSays(h, review(ownerFindingBlock("owner", routineOptions, tail), "nothing", "nothing", "nothing"))
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if len(rec.Findings) != 1 || rec.Findings[0].Answer != "" || rec.Findings[0].AnsweredBy != "" {
				t.Errorf("findings %+v", rec.Findings)
			}
			if writes := routineAdjWrites(h); len(writes) != 0 {
				t.Errorf("adj writes %q, want none", writes)
			}
		})
	}
}

// A draft's questions are routine only when every one is marked, and no key is in
// a major area, no adj check note stands, and the text has a question block. The
// decision text gives each question's key, or its number, with the recommendation.
func TestRoutineDraftNeedsEveryQuestionRoutine(t *testing.T) {
	const good = "Question: Which store?\nOptions:\n1. file: one file\n2. memory: in RAM\nRecommend: 2 - nothing reads it\nRoutine: yes\nDecision key: cache.store\n\n" +
		"Question: Which flag?\nOptions:\n1. short: -x\n2. long: --extra\nRecommend: 2 - spelled out\nRoutine: yes\n"
	routine, ok := RoutineDraft(good)
	if !ok || routine != "cache.store: 2 - memory\n#2: 2 - long" {
		t.Fatalf("all marked: %q, %v; want one line per question", routine, ok)
	}
	for name, text := range map[string]string{
		"an unmarked question":                       strings.Replace(good, "Recommend: 2 - spelled out\nRoutine: yes\n", "Recommend: 2 - spelled out\n", 1),
		"a major key":                                strings.Replace(good, "cache.store", "vendor.store", 1),
		"an adj check note":                          strings.Replace(good, "Decision key: cache.store\n", "Decision key: cache.store\nadj check cache.store: decided as adj 3.\n", 1),
		"no Question: block":                         "Some prose with no question.\n",
		"a key above the first question":             "Decision key: stack.store\n" + good,
		"an adj check note above the first question": "adj check cache.store: decided as adj 3.\n" + good,
	} {
		if got, ok := RoutineDraft(text); ok {
			t.Errorf("%s: routine %q, want not routine", name, got)
		}
	}
}

// The Routine questions section is in a run's brief, and in the spec draft's brief,
// only when the project's routine setting is on.
func TestRoutineSettingBriefSection(t *testing.T) {
	for _, on := range []bool{true, false} {
		h := newHarness(t, func(o *harnessOpts) {
			o.project = func(p *registry.Project) { p.AutoAnswerRoutine = on }
		})
		h.start()
		if got := strings.Contains(h.runner.requests()[0].Brief, "## Routine questions"); got != on {
			t.Errorf("setting %v: run brief has the section %v", on, got)
		}
		draft := draftBriefSections(SpecDraftConfig{Project: registry.Project{AutoAnswerRoutine: on}, Item: "S04"})
		found := slices.ContainsFunc(draft, func(s BriefSection) bool { return s.Title == "Routine questions" })
		if found != on {
			t.Errorf("setting %v: spec draft brief has the section %v", on, found)
		}
	}
}

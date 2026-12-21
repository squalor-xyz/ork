// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
)

// ork spec draft PROJECT ID (cli.spec-draft, adj 393; S179) drafts the item's
// spec with spec.draft, prints each section's current text and its new text,
// and asks y or n for each section it can apply. Only a yes calls
// spec.draft-apply, one call for each approved section.

const draftThreeSections = `{"item":"S1","sections":[
{"name":"Why","current":"The old why.","text":"A new why.","command":"slicer edit S1 --section Why --text 'A new why.' --render"},
{"name":"Files","current":"- a.go","text":"- b.go","problems":["b.go is not in the checkout"]},
{"name":"Failing tests","unchanged":true,"current":"- TestA: a."},
{"name":"Implement","current":"1. Old.","text":"1. New.","command":"slicer edit S1 --section Implement --text '1. New.' --render"},
{"name":"Check","current":"- go test","text":"- go test ./...","command":"slicer edit S1 --section Check --text '- go test ./...' --render"}],
"owner_needed":"Question: Which store?"}`

// draftCLI runs ork spec draft with the stub's replies and the owner's answers.
func draftCLI(t *testing.T, draft, answers string, terminal bool, args ...string) (int, string, string, *callLog) {
	t.Helper()
	log := &callLog{reply: func(method string, _ any) (string, error) {
		switch method {
		case daemon.MethodSpecDraft:
			return draft, nil
		case daemon.MethodSpecDraftApply:
			return `{"item":"S1","applied":[]}`, nil
		}
		t.Errorf("unexpected call %s", method)
		return `{}`, nil
	}}
	app := &App{Call: log.call, Input: strings.NewReader(answers), Terminal: func() bool { return terminal }}
	code, out, errs := runCLI(app, append([]string{"spec", "draft", "p", "S1"}, args...)...)
	return code, out, errs, log
}

func TestSpecDraftCLIPrintsCurrentThenNewText(t *testing.T) {
	code, out, errs, log := draftCLI(t, draftThreeSections, "n\nn\nn\n", true)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if len(log.calls) != 1 || log.calls[0] != `spec.draft {"project":"p","item":"S1"}` {
		t.Fatalf("calls %q", log.calls)
	}
	for _, pair := range [][2]string{
		{"The old why.", "A new why."},
		{"1. Old.", "1. New."},
		{"- go test\n", "- go test ./..."},
	} {
		oldAt, newAt := strings.Index(out, pair[0]), strings.Index(out, pair[1])
		if oldAt < 0 || newAt < oldAt {
			t.Errorf("%q must print before %q:\n%s", pair[0], pair[1], out)
		}
	}
	for _, want := range []string{"Why", "Files", "b.go is not in the checkout", "Failing tests", "unchanged", "Which store?", "Apply Why? [y/N]", "Apply Implement? [y/N]", "Apply Check? [y/N]"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// No prompt for a section with a problem or one left unchanged.
	for _, bad := range []string{"Apply Files?", "Apply Failing tests?"} {
		if strings.Contains(out, bad) {
			t.Errorf("output asks %q:\n%s", bad, out)
		}
	}

	// --json prints the draft and asks nothing and applies nothing.
	code, out, _, log = draftCLI(t, draftThreeSections, "", true, "--json")
	var got daemon.SpecDraftResult
	mustJSON(t, out, &got)
	if code != ExitOK || len(got.Sections) != 5 || len(log.calls) != 1 || strings.Contains(out, "Apply ") {
		t.Fatalf("--json: exit %d, %d sections, calls %q:\n%s", code, len(got.Sections), log.calls, out)
	}
}

func TestSpecDraftCLIAppliesOnlyApprovedSections(t *testing.T) {
	code, out, errs, log := draftCLI(t, draftThreeSections, "y\nn\ny\n", true)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	want := []string{
		`spec.draft {"project":"p","item":"S1"}`,
		`spec.draft-apply {"project":"p","item":"S1","sections":["Why"]}`,
		`spec.draft-apply {"project":"p","item":"S1","sections":["Check"]}`,
	}
	if strings.Join(log.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(log.calls, "\n"), strings.Join(want, "\n"))
	}
	// Why and Check were approved (y n y over Why, Implement and Check); Implement
	// was answered n.
	for _, line := range []string{"Applied Why", "Applied Check", "Skipped Implement", "2 of 5 sections applied"} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}
	if strings.Contains(out, "Applied Implement") {
		t.Errorf("an unapproved section was reported applied:\n%s", out)
	}

	// Input that ends is not a yes, and Enter alone is no.
	_, _, _, log = draftCLI(t, draftThreeSections, "\n", true)
	if len(log.calls) != 1 {
		t.Errorf("Enter and end of input must apply nothing: %q", log.calls)
	}
}

// S730 (adj 759, draft.answer-fold): --answer KEY=LABEL goes to spec.draft with
// the owner's name; the new draft prints and asks as any other.

const draftAnsweredTwo = `{"item":"S1","sections":[
{"name":"Why","current":"The old why.","text":"The store is memory (adj 42).","command":"slicer edit S1 --section Why --text 'The store is memory (adj 42).' --render"},
{"name":"Files","unchanged":true,"current":"- a.go"}],
"notices":["filed in adj: cache.store (adj 42)","already decided in adj: cli.flag (adj 77); not changed"]}`

func TestSpecDraftCLIAnswerSendsAnswersAndOwner(t *testing.T) {
	t.Setenv("ADJ_DECIDED_BY", "Jon Test")
	code, out, errs, log := draftCLI(t, draftAnsweredTwo, "y\n", true, "--answer", "cache.store=memory", "--answer", "#2=2")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	want := []string{
		`spec.draft {"project":"p","item":"S1","answers":["cache.store=memory","#2=2"],"by":"Jon Test"}`,
		`spec.draft-apply {"project":"p","item":"S1","sections":["Why"]}`,
	}
	if strings.Join(log.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(log.calls, "\n"), strings.Join(want, "\n"))
	}
	// The new draft is printed and asked about as any draft is.
	for _, line := range []string{"The store is memory (adj 42).", "Apply Why? [y/N]", "Applied Why", "1 of 2 sections applied"} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}

	// --json prints the new draft, notices included, and applies nothing.
	code, out, _, log = draftCLI(t, draftAnsweredTwo, "y\n", true, "--json", "--answer", "cache.store=memory")
	var got daemon.SpecDraftResult
	mustJSON(t, out, &got)
	if code != ExitOK || len(got.Sections) != 2 || len(got.Notices) != 2 || len(log.calls) != 1 || strings.Contains(out, "Apply ") {
		t.Fatalf("--json: exit %d, %d sections, %d notices, calls %q:\n%s", code, len(got.Sections), len(got.Notices), log.calls, out)
	}
	if want := `spec.draft {"project":"p","item":"S1","answers":["cache.store=memory"],"by":"Jon Test"}`; log.calls[0] != want {
		t.Errorf("call %q, want %q", log.calls[0], want)
	}

	// A draft with no answers sends neither answers nor owner.
	_, _, _, log = draftCLI(t, draftAnsweredTwo, "n\n", true)
	if want := `spec.draft {"project":"p","item":"S1"}`; len(log.calls) == 0 || log.calls[0] != want {
		t.Errorf("calls %q, want %q first", log.calls, want)
	}

	// A value with no = is a usage error, and nothing is called.
	for _, args := range [][]string{{"--answer", "cache.store"}, {"--answer", "cache.store=memory", "--answer", "#2"}} {
		code, _, errs, log := draftCLI(t, draftAnsweredTwo, "", true, args...)
		if code != ExitUsage || len(log.calls) != 0 || !strings.Contains(errs, "KEY=") {
			t.Errorf("%v: exit %d, calls %q, stderr %q", args, code, log.calls, errs)
		}
	}
}

func TestSpecDraftCLIAnswerPrintsNotices(t *testing.T) {
	code, out, errs, _ := draftCLI(t, draftAnsweredTwo, "n\n", true, "--answer", "cache.store=memory")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	why := strings.Index(out, "== Why ==")
	if why < 0 {
		t.Fatalf("no Why section:\n%s", out)
	}
	for _, notice := range []string{"filed in adj: cache.store (adj 42)", "already decided in adj: cli.flag (adj 77); not changed"} {
		at := strings.Index(out, notice)
		if at < 0 || at > why {
			t.Errorf("notice %q must print before the sections (at %d, Why at %d):\n%s", notice, at, why, out)
		}
	}
	// A draft with no notices prints none.
	_, out, _, _ = draftCLI(t, draftThreeSections, "n\nn\nn\n", true)
	if strings.Contains(out, "filed in adj") {
		t.Errorf("a notice with no answers:\n%s", out)
	}
}

func TestSpecDraftCLIRefusesWithoutATerminal(t *testing.T) {
	code, out, errs, log := draftCLI(t, draftThreeSections, "y\ny\ny\n", false)
	if code == ExitOK {
		t.Fatalf("no terminal must fail: %s %s", out, errs)
	}
	if !strings.Contains(errs, "needs a terminal") {
		t.Errorf("stderr must say why: %q", errs)
	}
	for _, call := range log.calls {
		if strings.HasPrefix(call, daemon.MethodSpecDraftApply) {
			t.Errorf("an approval without a terminal: %q", log.calls)
		}
	}
}

func TestSpecDraftCLIWithoutDaemon(t *testing.T) {
	app := &App{Socket: filepath.Join(shortDir(t), "none.sock"), Terminal: func() bool { return true }, Input: strings.NewReader("y\n")}
	code, out, errs := runCLI(app, "spec", "draft", "p", "S1")
	if code != ExitFailure || !strings.Contains(errs, "No daemon connection; action unavailable") || out != "" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, out, errs)
	}
}

// applyCLI runs ork spec draft --apply with no terminal and no input. The apply
// stub reports every section it was sent as applied, or replies with applyErr.
func applyCLI(t *testing.T, draft string, applyErr error, args ...string) (int, string, string, *callLog) {
	t.Helper()
	log := &callLog{reply: func(method string, params any) (string, error) {
		switch method {
		case daemon.MethodSpecDraft:
			return draft, nil
		case daemon.MethodSpecDraftApply:
			if applyErr != nil {
				return "", applyErr
			}
			p, _ := params.(daemon.SpecDraftApplyParams)
			b, _ := json.Marshal(daemon.SpecDraftApplyResult{Item: p.Item, Applied: p.Sections})
			return string(b), nil
		}
		t.Errorf("unexpected call %s", method)
		return `{}`, nil
	}}
	app := &App{Call: log.call, Terminal: func() bool { return false }}
	code, out, errs := runCLI(app, append([]string{"spec", "draft", "p", "S1", "--apply"}, args...)...)
	return code, out, errs, log
}

func TestSpecDraftCLIApplyWritesEverySectionInOneCall(t *testing.T) {
	code, out, errs, log := applyCLI(t, draftThreeSections, nil)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	want := []string{
		`spec.draft {"project":"p","item":"S1"}`,
		`spec.draft-apply {"project":"p","item":"S1","sections":["Why","Implement","Check"]}`,
	}
	if strings.Join(log.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(log.calls, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range []string{"Applied Why (uncommitted)", "Applied Implement (uncommitted)", "Applied Check (uncommitted)", "3 of 5 sections applied", "Owner needed:", "Which store?"} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}
	if strings.Contains(out, "Apply Why? [y/N]") {
		t.Errorf("--apply must not ask:\n%s", out)
	}
}

func TestSpecDraftCLIApplyPrintsProblemsAndSkipsThoseSections(t *testing.T) {
	code, out, errs, log := applyCLI(t, draftThreeSections, nil)
	if code != ExitOK {
		t.Fatalf("a skipped problem section must still exit 0: exit %d: %s %s", code, out, errs)
	}
	for _, line := range []string{"Problem in Files: b.go is not in the checkout", "Files has a problem and cannot be applied.", "Failing tests: unchanged"} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}
	if len(log.calls) != 2 {
		t.Fatalf("calls %q", log.calls)
	}
	apply := log.calls[1]
	for _, bad := range []string{`"Files"`, `"Failing tests"`} {
		if strings.Contains(apply, bad) {
			t.Errorf("apply call names %s: %s", bad, apply)
		}
	}
}

// S741: --apply prints no == NAME == header, so each problem line names its
// own section. The interactive mode keeps Problem: under its header.

const draftTwoProblemSections = `{"item":"S1","sections":[
{"name":"Why","current":"The old why.","text":"A new why.","command":"slicer edit S1 --section Why --text 'A new why.' --render"},
{"name":"Files","current":"- a.go","text":"- b.go","problems":["b.go is not in the checkout"]},
{"name":"Failing tests","current":"- TestA: a.","text":"- TestB: b.","problems":["TestA is not named in the slice"]},
{"name":"Check","current":"- go test","text":"- go test ./...","command":"slicer edit S1 --section Check --text '- go test ./...' --render"}]}`

func TestSpecDraftCLIApplyNamesTheSectionOnEachProblemLine(t *testing.T) {
	code, out, errs, log := draftCLI(t, draftTwoProblemSections, "", false, "--apply")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Problem: ") {
			t.Errorf("a problem line names no section: %q\n%s", line, out)
		}
	}
	files := strings.Index(out, "\nProblem in Files: b.go is not in the checkout\n")
	filesSkipped := strings.Index(out, "\nFiles has a problem and cannot be applied.\n")
	tests := strings.Index(out, "\nProblem in Failing tests: TestA is not named in the slice\n")
	if files < 0 || tests < 0 || filesSkipped < 0 {
		t.Fatalf("output lacks a problem line (Files %d, skipped %d, Failing tests %d):\n%s", files, filesSkipped, tests, out)
	}
	if files > filesSkipped || filesSkipped > tests {
		t.Errorf("Problem in Files must come before the Files line, which comes before Problem in Failing tests:\n%s", out)
	}
	if len(log.calls) != 2 || log.calls[1] != `spec.draft-apply {"project":"p","item":"S1","sections":["Why","Check"]}` {
		t.Errorf("calls %q", log.calls)
	}
}

// TestSpecDraftCLIShowsAnAdvisoryAsANote: an advisory prints as a note and does
// not stop its section from applying, in the apply and the interactive modes
// (S1312, adj 1375).
func TestSpecDraftCLIShowsAnAdvisoryAsANote(t *testing.T) {
	const note = "Check entry: a rewrap note"
	const fixture = `{"item":"S1","sections":[
{"name":"Implement","current":"1. Old.","text":"Rewrap the lines.","command":"slicer edit S1 --section Implement --text 'Rewrap the lines.' --render"},
{"name":"Check","current":"- go test","text":"- go test ./...","command":"slicer edit S1 --section Check --text '- go test ./...' --render","advisories":["` + note + `"]}]}`
	t.Run("apply", func(t *testing.T) {
		code, out, errs, log := draftCLI(t, fixture, "", false, "--apply")
		if code != ExitOK {
			t.Fatalf("exit %d: %s %s", code, out, errs)
		}
		if !strings.Contains(out, "Note in Check: "+note) {
			t.Errorf("output lacks the note:\n%s", out)
		}
		if want := `spec.draft-apply {"project":"p","item":"S1","sections":["Implement","Check"]}`; len(log.calls) != 2 || log.calls[1] != want {
			t.Errorf("calls %q, want the note's section applied: %s", log.calls, want)
		}
	})
	t.Run("interactive", func(t *testing.T) {
		code, out, errs, _ := draftCLI(t, fixture, "n\nn\n", true)
		if code != ExitOK {
			t.Fatalf("exit %d: %s %s", code, out, errs)
		}
		if !strings.Contains(out, "Note: "+note) {
			t.Errorf("output lacks the note:\n%s", out)
		}
	})
}

func TestSpecDraftCLIInteractiveKeepsPlainProblemLine(t *testing.T) {
	code, out, errs, _ := draftCLI(t, draftThreeSections, "n\nn\nn\n", true)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	header := strings.Index(out, "== Files ==")
	problem := strings.Index(out, "Problem: b.go is not in the checkout")
	if header < 0 || problem < header {
		t.Errorf("Problem: must follow == Files == (header %d, problem %d):\n%s", header, problem, out)
	}
	if strings.Contains(out, "Problem in ") {
		t.Errorf("the interactive mode names the section on a problem line:\n%s", out)
	}
}

func TestSpecDraftCLIApplyWithNothingToApplyMakesNoApplyCall(t *testing.T) {
	draft := `{"item":"S1","sections":[
{"name":"Files","current":"- a.go","text":"- b.go","problems":["b.go is not in the checkout"]},
{"name":"Failing tests","unchanged":true,"current":"- TestA: a."}]}`
	code, out, errs, log := applyCLI(t, draft, nil)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if len(log.calls) != 1 || log.calls[0] != `spec.draft {"project":"p","item":"S1"}` {
		t.Fatalf("calls %q", log.calls)
	}
	if !strings.Contains(out, "0 of 2 sections applied") {
		t.Errorf("output lacks the count:\n%s", out)
	}
}

func TestSpecDraftCLIApplyReportsDaemonRefusal(t *testing.T) {
	refusal := &ipc.Error{Code: daemon.CodeRefused, Message: "spec changed since the draft"}
	code, out, errs, _ := applyCLI(t, draftThreeSections, refusal)
	if code == ExitOK {
		t.Fatalf("a refusal must fail: %s %s", out, errs)
	}
	// failErrWith prints a refusal bare, without the call's prefix (prompt.go).
	if !strings.Contains(errs, "spec changed since the draft") {
		t.Errorf("stderr %q", errs)
	}
	if strings.Contains(out, "Applied") {
		t.Errorf("a refused apply printed an Applied line:\n%s", out)
	}

	// Any other error keeps the call's prefix.
	code, out, errs, _ = applyCLI(t, draftThreeSections, &ipc.Error{Code: daemon.CodeNotFound, Message: "no draft of S1"})
	if code == ExitOK || !strings.HasPrefix(errs, "ork: spec draft failed: no draft of S1") || strings.Contains(out, "Applied") {
		t.Errorf("exit %d\nstdout: %q\nstderr: %q", code, out, errs)
	}
}

func TestSpecDraftCLIApplyRejectsJSON(t *testing.T) {
	code, out, errs, log := applyCLI(t, draftThreeSections, nil, "--json")
	if code != ExitUsage || len(log.calls) != 0 {
		t.Fatalf("exit %d, calls %q, stdout %q, stderr %q", code, log.calls, out, errs)
	}
	// A usage error prints as JSON on stdout when --json is set.
	if !strings.Contains(out+errs, "--apply cannot be used with --json") {
		t.Errorf("the usage error must name the conflict: stdout %q, stderr %q", out, errs)
	}
}

func TestSpecDraftCLIWithoutDaemonApply(t *testing.T) {
	app := &App{Socket: filepath.Join(shortDir(t), "none.sock"), Terminal: func() bool { return false }}
	code, out, errs := runCLI(app, "spec", "draft", "p", "S1", "--apply")
	if code != ExitFailure || !strings.Contains(errs, "No daemon connection; action unavailable") || out != "" {
		t.Fatalf("exit %d\nstdout: %q\nstderr: %q", code, out, errs)
	}
}

func TestSpecDraftCLIUsage(t *testing.T) {
	for _, args := range [][]string{{"spec"}, {"spec", "nope"}, {"spec", "draft"}, {"spec", "draft", "p"}, {"spec", "draft", "p", "S1", "extra"}} {
		code, _, errs, log := runWith(t, args)
		if code != ExitUsage || len(log.calls) != 0 {
			t.Errorf("%v: exit %d, calls %q, stderr %q", args, code, log.calls, errs)
		}
	}
}

func runWith(t *testing.T, args []string) (int, string, string, *callLog) {
	t.Helper()
	log := &callLog{}
	app := &App{Call: log.call, Terminal: func() bool { return true }}
	code, out, errs := runCLI(app, args...)
	return code, out, errs, log
}

// draftManyCLI runs ork spec draft with one reply per item. applyErr and
// checkErr fail that item's call. A spec.check reply is the JSON for that item.
func draftManyCLI(t *testing.T, drafts, checks map[string]string, applyErr, checkErr map[string]error, args ...string) (int, string, string, *callLog) {
	t.Helper()
	app, log := draftManyApp(t, drafts, checks, applyErr, checkErr)
	code, out, errs := runCLI(app, append([]string{"spec", "draft"}, args...)...)
	return code, out, errs, log
}

// draftManyApp is the App of draftManyCLI, with no terminal, and its call log:
// one spec.draft and one spec.check reply per item (S847).
func draftManyApp(t *testing.T, drafts, checks map[string]string, applyErr, checkErr map[string]error) (*App, *callLog) {
	t.Helper()
	log := &callLog{reply: func(method string, params any) (string, error) {
		switch method {
		case daemon.MethodSpecDraft:
			p := params.(daemon.SpecDraftParams)
			body, ok := drafts[p.Item]
			if !ok {
				t.Errorf("no draft for %s", p.Item)
				return `{}`, nil
			}
			return body, nil
		case daemon.MethodSpecDraftApply:
			if applyErr != nil {
				p := params.(daemon.SpecDraftApplyParams)
				if err := applyErr[p.Item]; err != nil {
					return "", err
				}
			}
			p := params.(daemon.SpecDraftApplyParams)
			b, _ := json.Marshal(daemon.SpecDraftApplyResult{Item: p.Item, Applied: p.Sections})
			return string(b), nil
		case daemon.MethodSpecCheck:
			p := params.(daemon.SpecCheckParams)
			if len(p.Items) != 1 {
				t.Errorf("spec.check items %v", p.Items)
			}
			if checkErr != nil {
				if err := checkErr[p.Items[0]]; err != nil {
					return "", err
				}
			}
			body, ok := checks[p.Items[0]]
			if !ok {
				t.Errorf("no spec.check for %s", p.Items[0])
				return `{}`, nil
			}
			return body, nil
		}
		t.Errorf("unexpected call %s", method)
		return `{}`, nil
	}}
	return &App{Call: log.call, Terminal: func() bool { return false }}, log
}

func TestSpecDraftCLICheckRunsEachSlice(t *testing.T) {
	draftS1 := strings.Replace(draftThreeSections, ",\n\"owner_needed\":\"Question: Which store?\"", "", 1)
	const draftS2 = `{"item":"S2","sections":[
{"name":"Why","current":"Old.","text":"New.","command":"slicer edit S2 --section Why --text 'New.' --render"}]}`
	const checkS1 = `{"items":[{"item":"S1","ready":true,"notices":["filed in adj: cache.store (adj 42)"]}]}`
	const checkS2 = `{"items":[{"item":"S2","ready":false,"findings":["the Check section names no command"]}]}`
	code, out, errs, log := draftManyCLI(t,
		map[string]string{"S1": draftS1, "S2": draftS2},
		map[string]string{"S1": checkS1, "S2": checkS2},
		nil, nil,
		"p", "S1", "S2", "--apply", "--check")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	want := []string{
		`spec.draft {"project":"p","item":"S1"}`,
		`spec.draft-apply {"project":"p","item":"S1","sections":["Why","Implement","Check"]}`,
		`spec.check {"project":"p","items":["S1"]}`,
		`spec.draft {"project":"p","item":"S2"}`,
		`spec.draft-apply {"project":"p","item":"S2","sections":["Why"]}`,
		`spec.check {"project":"p","items":["S2"]}`,
	}
	if strings.Join(log.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(log.calls, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range []string{
		"Applied Why (uncommitted)", "Applied Implement (uncommitted)", "Applied Check (uncommitted)",
		"3 of 5 sections applied", "Problem in Files: b.go is not in the checkout",
		"filed in adj: cache.store (adj 42)", "S1: ready",
		"Applied Why (uncommitted)", "1 of 1 sections applied",
		"held: S2: the Check section names no command", "S2: held",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("output lacks %q:\n%s", line, out)
		}
	}
	finding := strings.Index(out, "held: S2: the Check section names no command")
	held := strings.Index(out, "S2: held")
	ready := strings.Index(out, "S1: ready")
	if finding < 0 || held < finding || ready < 0 || ready > finding {
		t.Errorf("S1: ready, the finding and S2: held are out of order (ready %d, finding %d, held %d):\n%s", ready, finding, held, out)
	}
	if strings.Contains(out, "Apply ") || strings.Contains(out, "[y/N]") {
		t.Errorf("the command asked:\n%s", out)
	}

	t.Run("waits", func(t *testing.T) {
		code, out, errs, _ := draftManyCLI(t,
			map[string]string{"S1": draftS1},
			map[string]string{"S1": `{"items":[{"item":"S1","ready":false,"waits_on":[12,34]}]}`},
			nil, nil, "p", "S1", "--apply", "--check")
		if code != ExitOK || !strings.Contains(out, "held: S1 waits on adj 12, adj 34") || !strings.Contains(out, "S1: held") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errs)
		}
	})
	t.Run("no spec", func(t *testing.T) {
		code, out, errs, _ := draftManyCLI(t,
			map[string]string{"S1": draftS1},
			map[string]string{"S1": `{"items":[{"item":"S1","no_spec":true}]}`},
			nil, nil, "p", "S1", "--apply", "--check")
		if code != ExitOK || !strings.Contains(out, "S1: no slice spec; run `slicer promote S1`") || !strings.Contains(out, "S1: held") || strings.Contains(out, "S1: ready") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errs)
		}
	})
	t.Run("carved", func(t *testing.T) {
		code, out, errs, _ := draftManyCLI(t,
			map[string]string{"S1": draftS1},
			map[string]string{"S1": `{"items":[{"item":"S1","ready":true,"carved":["S1a","S1b"]}]}`},
			nil, nil, "p", "S1", "--apply", "--check")
		if code != ExitOK || !strings.Contains(out, "spec check: carved S1 into 2 slivers: S1a, S1b") || !strings.Contains(out, "S1: ready") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errs)
		}
	})
	t.Run("question text", func(t *testing.T) {
		code, out, errs, _ := draftManyCLI(t,
			map[string]string{"S1": draftS1},
			map[string]string{"S1": `{"items":[{"item":"S1","ready":false,"questions":[{"text":"Question: Which store?"}]}]}`},
			nil, nil, "p", "S1", "--apply", "--check")
		if code != ExitOK || code == ExitWaitQuestion || !strings.Contains(out, "Question: Which store?") || !strings.Contains(out, "S1: held") || strings.Contains(out, "[y/N]") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errs)
		}
	})
	t.Run("check error stops", func(t *testing.T) {
		code, out, errs, log := draftManyCLI(t,
			map[string]string{"S1": draftS1, "S2": draftS2},
			map[string]string{},
			nil, map[string]error{"S1": &ipc.Error{Code: daemon.CodeNotFound, Message: "no spec check row"}},
			"p", "S1", "S2", "--apply", "--check")
		if code == ExitOK || !strings.HasPrefix(errs, "ork: spec draft failed: no spec check row") || strings.Contains(out, "S1: ready") {
			t.Fatalf("exit %d\nstdout %q\nstderr %q", code, out, errs)
		}
		for _, call := range log.calls {
			if strings.Contains(call, `"item":"S2"`) {
				t.Errorf("a later id was drafted after the check error: %q", log.calls)
			}
		}
	})
	t.Run("apply error stops", func(t *testing.T) {
		code, out, errs, log := draftManyCLI(t,
			map[string]string{"S1": draftS1, "S2": draftS2},
			map[string]string{"S1": checkS1, "S2": checkS2},
			map[string]error{"S1": &ipc.Error{Code: daemon.CodeNotFound, Message: "no draft of S1"}},
			nil, "p", "S1", "S2", "--apply", "--check")
		if code == ExitOK || !strings.HasPrefix(errs, "ork: spec draft failed: no draft of S1") || strings.Contains(out, "Applied") || strings.Contains(out, "S1: ready") {
			t.Fatalf("exit %d\nstdout %q\nstderr %q", code, out, errs)
		}
		for _, call := range log.calls {
			if strings.Contains(call, "spec.check") || strings.Contains(call, `"item":"S2"`) {
				t.Errorf("the command continued after the apply error: %q", log.calls)
			}
		}
	})
	t.Run("answer one id", func(t *testing.T) {
		t.Setenv("ADJ_DECIDED_BY", "Jon Test")
		code, _, errs, log := draftManyCLI(t,
			map[string]string{"S1": draftS1},
			map[string]string{"S1": checkS1},
			nil, nil, "p", "S1", "--apply", "--check", "--answer", "cache.store=memory")
		if code != ExitOK {
			t.Fatalf("exit %d: %s", code, errs)
		}
		if len(log.calls) == 0 || log.calls[0] != `spec.draft {"project":"p","item":"S1","answers":["cache.store=memory"],"by":"Jon Test"}` {
			t.Fatalf("calls %q", log.calls)
		}
	})
}

func TestSpecDraftCLICheckHoldsAnOpenQuestion(t *testing.T) {
	const draftS2 = `{"item":"S2","sections":[
{"name":"Why","current":"Old.","text":"New.","command":"slicer edit S2 --section Why --text 'New.' --render"}]}`
	code, out, errs, log := draftManyCLI(t,
		map[string]string{"S1": draftThreeSections, "S2": draftS2},
		map[string]string{"S2": `{"items":[{"item":"S2","ready":true}]}`},
		nil, nil, "p", "S1", "S2", "--apply", "--check")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if !strings.Contains(out, "S1 QUESTION:") || !strings.Contains(out, "Question: Which store?") {
		t.Fatalf("output lacks the question:\n%s", out)
	}
	want := []string{
		`spec.draft {"project":"p","item":"S1"}`,
		`spec.draft {"project":"p","item":"S2"}`,
		`spec.draft-apply {"project":"p","item":"S2","sections":["Why"]}`,
		`spec.check {"project":"p","items":["S2"]}`,
	}
	if strings.Join(log.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(log.calls, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(out, "S2: ready") == false {
		t.Errorf("the next id did not finish:\n%s", out)
	}
}

// One blank line separates each id's block of --apply --check, and the output
// does not end in a blank line (S847, adj 866).
func TestSpecDraftCLICheckSeparatesSlices(t *testing.T) {
	draftS1 := strings.Replace(draftThreeSections, ",\n\"owner_needed\":\"Question: Which store?\"", "", 1)
	const draftS2 = `{"item":"S2","sections":[
{"name":"Why","current":"Old.","text":"New.","command":"slicer edit S2 --section Why --text 'New.' --render"}]}`
	code, out, errs, _ := draftManyCLI(t,
		map[string]string{"S1": draftS1, "S2": draftS2},
		map[string]string{
			"S1": `{"items":[{"item":"S1","ready":true,"notices":["filed in adj: cache.store (adj 42)"]}]}`,
			"S2": `{"items":[{"item":"S2","ready":false,"findings":["the Check section names no command"]}]}`,
		},
		nil, nil, "p", "S1", "S2", "--apply", "--check")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if !strings.Contains(out, "S1: ready\n\nSpec draft of S2:") {
		t.Errorf("one blank line does not separate S1 and S2:\n%q", out)
	}
	if strings.HasSuffix(out, "\n\n") {
		t.Errorf("the output ends in a blank line:\n%q", out)
	}
	if strings.HasPrefix(out, "\n") {
		t.Errorf("the output starts with a blank line:\n%q", out)
	}
}

// A question prints its text indented two spaces under ID QUESTION:, each
// line of it, and a blank line follows before the next id (S847, adj 866).
func TestSpecDraftCLICheckIndentsTheQuestion(t *testing.T) {
	const draftS2 = `{"item":"S2","sections":[
{"name":"Why","current":"Old.","text":"New.","command":"slicer edit S2 --section Why --text 'New.' --render"}]}`
	checks := map[string]string{"S2": `{"items":[{"item":"S2","ready":true}]}`}
	code, out, errs, _ := draftManyCLI(t,
		map[string]string{"S1": draftThreeSections, "S2": draftS2},
		checks, nil, nil, "p", "S1", "S2", "--apply", "--check")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if !strings.Contains(out, "S1 QUESTION:\n  Question: Which store?\n\nSpec draft of S2:") {
		t.Errorf("the question is not indented under S1 QUESTION: with a blank line after it:\n%q", out)
	}

	twoLines := strings.Replace(draftThreeSections, `"Question: Which store?"`, `"Question: Which store?\nOptions: memory or disk"`, 1)
	code, out, errs, _ = draftManyCLI(t,
		map[string]string{"S1": twoLines, "S2": draftS2},
		checks, nil, nil, "p", "S1", "S2", "--apply", "--check")
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	if !strings.Contains(out, "S1 QUESTION:\n  Question: Which store?\n  Options: memory or disk\n\nSpec draft of S2:") {
		t.Errorf("both lines of the question are not indented two spaces:\n%q", out)
	}
}

func TestSpecDraftCLIApplyStaysOneSlice(t *testing.T) {
	code, out, errs, log := applyCLI(t, draftThreeSections, nil)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, out, errs)
	}
	for _, call := range log.calls {
		if strings.Contains(call, "spec.check") {
			t.Errorf("--apply called spec.check: %q", log.calls)
		}
	}
	if strings.Contains(out, "S1: ready") || strings.Contains(out, ": held") {
		t.Errorf("--apply printed a result line:\n%s", out)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"p", "S1", "S2", "--apply"}, "spec draft takes PROJECT ID"},
		{[]string{"p", "S1", "--check"}, "--check requires --apply"},
		{[]string{"p", "S1", "--apply", "--check", "--json"}, "--check cannot be used with --json"},
		{[]string{"p", "S1", "S2", "--answer", "cache.store=memory"}, "--answer takes one id"},
		{[]string{"p", "S1", "S2", "--apply", "--check", "--answer", "cache.store=memory"}, "--answer takes one id"},
	} {
		code, out, errs, log := draftManyCLI(t, nil, nil, nil, nil, tc.args...)
		if code != ExitUsage || len(log.calls) != 0 || !strings.Contains(out+errs, tc.want) {
			t.Errorf("%v: exit %d, calls %q, stdout %q, stderr %q, want %q", tc.args, code, log.calls, out, errs, tc.want)
		}
	}
}

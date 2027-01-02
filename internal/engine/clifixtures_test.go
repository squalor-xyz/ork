// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestCLIFixturesFor(t *testing.T) {
	// A path the table maps gives its fixtures, in the table's order.
	want := []string{"status-summary", "status-summary-long", "summary-real", "summary-release-target"}
	if got := cliFixturesFor(cliRenderFixtureFiles, "internal/cli/status_summary.go"); !reflect.DeepEqual(got, want) {
		t.Errorf("cliFixturesFor(status_summary.go) = %v, want %v", got, want)
	}
	// Every file of the table gives exactly the fixtures that list it, in the
	// order of the table.
	table := CLIRenderFixtureFiles()
	if len(table) == 0 {
		t.Fatal("the table is empty")
	}
	for _, entry := range table {
		for _, file := range entry.Files {
			var wantNames []string
			for _, other := range table {
				if slices.Contains(other.Files, file) {
					wantNames = append(wantNames, other.Fixture)
				}
			}
			if got := cliFixturesFor(cliRenderFixtureFiles, file); !reflect.DeepEqual(got, wantNames) {
				t.Errorf("cliFixturesFor(%s) = %v, want %v", file, got, wantNames)
			}
		}
	}
	// A path no fixture lists gives none.
	for _, path := range []string{"internal/cli/unmapped.go", "internal/cli/status_summary_test.go", "internal/tui/model.go", ""} {
		if got := cliFixturesFor(cliRenderFixtureFiles, path); len(got) != 0 {
			t.Errorf("cliFixturesFor(%q) = %v, want none", path, got)
		}
	}
}

// specdraft.go is printed by the spec-draft and spec-draft-apply fixtures, so a
// change to it points the UI pass at them (S743, adj 763).
func TestCLIFixturesForSpecDraft(t *testing.T) {
	path := "internal/cli/specdraft.go"
	want := []string{"spec-draft", "spec-draft-apply"}
	if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, want) {
		t.Fatalf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}, cliChange{}, cliRenderFixtureFiles).Body
	var line string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- `"+path+"`") {
			line = l
		}
	}
	if line != "- `"+path+"`: spec-draft,spec-draft-apply" {
		t.Errorf("the line for %s is %q, want it to name spec-draft,spec-draft-apply", path, line)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
	}
}

// stats.go is printed by the friction, score and usage fixtures (S768, adj 781;
// S858; S901, adj 872).
func TestCLIFixturesForStats(t *testing.T) {
	path := "internal/cli/stats.go"
	want := []string{"stats-friction", "stats-score", "stats-trial", "stats-usage"}
	if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, want) {
		t.Errorf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}, cliChange{}, cliRenderFixtureFiles).Body
	var line string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- `"+path+"`") {
			line = l
		}
	}
	if line != "- `"+path+"`: stats-friction,stats-score,stats-trial,stats-usage" {
		t.Errorf("the line for %s is %q, want it to name stats-friction,stats-score,stats-trial,stats-usage", path, line)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
	}
}

func TestCLIFixturesForFeedback(t *testing.T) {
	path := "internal/cli/feedback.go"
	want := []string{"feedback"}
	if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, want) {
		t.Errorf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}, cliChange{}, cliRenderFixtureFiles).Body
	if !slices.Contains(strings.Split(body, "\n"), "- `"+path+"`: feedback") {
		t.Errorf("the section has no line naming feedback for %s:\n%s", path, body)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
	}
}

// dashboard.go runs the relay report pages since S1103 (ork dashboard --project
// NAME replaced ork stats --report and --serve), so a change to it points the
// UI pass at the report fixtures as well as its own.
func TestCLIFixturesForDashboard(t *testing.T) {
	path := "internal/cli/dashboard.go"
	want := []string{"report-html", "report-live", "report-text-400", "dashboard-html", "dashboard-live", "dashboard-text", "dashboard-text-400", "dashboard-partial-text", "dashboard-empty-text", "dashboard-static", "dashboard-help"}
	if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, want) {
		t.Errorf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
}

// api.go is printed by the api fixture, so a change to it points the UI pass at
// it instead of none (S832, adj 823, adj 824).
func TestCLIFixturesForAPI(t *testing.T) {
	path := "internal/cli/api.go"
	want := []string{"api", "api-pyinspect", "api-spec-no-decision-log", "api-color", "api-refs-guards"}
	if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, want) {
		t.Fatalf("cliFixturesFor(%s) = %v, want %v", path, got, want)
	}
	body := cliFixturesSection([]string{path}, cliChange{}, cliRenderFixtureFiles).Body
	if !slices.Contains(strings.Split(body, "\n"), "- `"+path+"`: api,api-pyinspect,api-spec-no-decision-log,api-color,api-refs-guards") {
		t.Errorf("the section has no line naming api for %s:\n%s", path, body)
	}
	if strings.Contains(body, "No fixture prints this file's output") {
		t.Errorf("the section says no fixture prints %s:\n%s", path, body)
	}
	if got := cliFixturesFor(cliRenderFixtureFiles, "internal/cli/apimoved.go"); !reflect.DeepEqual(got, []string{"api", "api-moved"}) {
		t.Errorf("cliFixturesFor(internal/cli/apimoved.go) = %v, want [api api-moved]", got)
	}
	for _, path := range []string{"internal/cli/apirunsplit.go", "internal/cli/apiworktree.go"} {
		if got := cliFixturesFor(cliRenderFixtureFiles, path); !reflect.DeepEqual(got, []string{"api"}) {
			t.Errorf("cliFixturesFor(%s) = %v, want [api]", path, got)
		}
	}
}

const s734Diff = "diff --git a/internal/cli/cli.go b/internal/cli/cli.go\n" +
	"--- a/internal/cli/cli.go\n" +
	"+++ b/internal/cli/cli.go\n" +
	"@@ -10,0 +11,6 @@\n" +
	"+\tfmt.Fprintln(stderr, \"ork: waiting for the daemon to restart\")\n" +
	"+\t// fmt.Fprintln(stderr, \"a commented out print line\")\n" +
	"+\treturn fmt.Errorf(\"the daemon did not answer at %s within %s\", sock, d)\n" +
	"+\tname := \"a literal on a line with no call\"\n" +
	"-\tfmt.Fprintln(stderr, \"a removed output line\")\n" +
	" \tfmt.Fprintln(stderr, \"a context output line\")\n" +
	"+++ fmt.Fprintln(stderr, \"a header lookalike line\")\n"

func TestAddedOutputFragments(t *testing.T) {
	want := []string{"ork: waiting for the daemon to restart", "the daemon did not answer at"}
	if got := addedOutputFragments(s734Diff); !reflect.DeepEqual(got, want) {
		t.Errorf("addedOutputFragments(S734 diff) = %q, want %q", got, want)
	}

	for name, tc := range map[string]struct {
		diff string
		want []string
	}{
		"empty":              {"", nil},
		"no added lines":     {"-\tfmt.Fprintln(w, \"only a removed line\")\n", nil},
		"short fragment":     {"+\tfmt.Fprintln(w, \"short\")\n", nil},
		"no letter":          {"+\tfmt.Fprintln(w, \"12345678\")\n", nil},
		"verbs split":        {"+\tfmt.Fprintf(w, \"alpha one %s beta two %v gamma three %w delta four\", a, b, c)\n", []string{"alpha one", "beta two", "gamma three", "delta four"}},
		"width verb":         {"+\tfmt.Fprintf(w, \"row %-12s of the table\", a)\n", []string{"of the table"}},
		"newline split":      {"+\tfmt.Fprint(w, \"first line here\\nsecond line here\\n\")\n", []string{"first line here", "second line here"}},
		"raw string":         {"+\tfmt.Fprintln(w, `a raw string line`)\n", []string{"a raw string line"}},
		"escaped quote":      {"+\tfmt.Fprintln(w, \"say \\\"hello there\\\" now\")\n", []string{"say \"hello there\" now"}},
		"errors new":         {"+\treturn errors.New(\"an error from errors.New\")\n", []string{"an error from errors.New"}},
		"write string":       {"+\tb.WriteString(\"text written by WriteString\")\n", []string{"text written by WriteString"}},
		"sprintf":            {"+\ts := fmt.Sprintf(\"built by Sprintf %d\", n)\n", []string{"built by Sprintf"}},
		"print":              {"+\tfmt.Printf(\"printed by Printf\\n\")\n", []string{"printed by Printf"}},
		"duplicates":         {"+\tfmt.Fprintln(w, \"the same fragment\")\n+\tfmt.Fprintln(w, \"the same fragment\")\n", []string{"the same fragment"}},
		"cap at six":         {"+\tfmt.Fprint(w, \"aaaaaaaa\\nbbbbbbbb\\ncccccccc\\ndddddddd\\neeeeeeee\\nffffffff\\ngggggggg\\n\")\n", []string{"aaaaaaaa", "bbbbbbbb", "cccccccc", "dddddddd", "eeeeeeee", "ffffffff"}},
		"two lines in order": {"+\tfmt.Fprintln(w, \"zulu line one\")\n+\tfmt.Fprintln(w, \"alpha line two\")\n", []string{"zulu line one", "alpha line two"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := addedOutputFragments(tc.diff); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("addedOutputFragments = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnrenderedFragmentsNamesStringsNoRenderShows(t *testing.T) {
	added := map[string][]string{
		"internal/cli/b.go": {"alpha from b", "zulu from a"},
		"internal/cli/a.go": {"zulu from a", "shown in a render"},
	}
	renders := []string{"one view", "a line: shown in a render, then more"}
	want := []string{"zulu from a", "alpha from b"}
	if got := unrenderedFragments(added, renders); !reflect.DeepEqual(got, want) {
		t.Errorf("unrenderedFragments = %q, want %q", got, want)
	}
	if got := unrenderedFragments(added, nil); got != nil {
		t.Errorf("unrenderedFragments with no renders = %q, want nil", got)
	}
}

// A gate brief names the output strings the diff adds that no UI-pass render
// shows, and the card keeps them; renders that show every string add neither
// (S1831).
func TestGateBriefNamesOutputNoRenderShows(t *testing.T) {
	const title = "CLI output no render shows"
	const shown, missing = "ork: waiting for the daemon to restart", "the daemon did not answer at"
	for name, tc := range map[string]struct {
		render string
		want   []string
	}{
		"one string not shown": {"$ ork x\n" + shown + "\n", []string{missing}},
		"every string shown":   {shown + "\n" + missing + " /sock\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			h := cliDiffHarness(t, "- `internal/cli/cli.go`", []string{"internal/cli/cli.go"}, nil, func(W string) []clitest.Route {
				return []clitest.Route{diffU0Route(W, "internal/cli/cli.go", s734Diff)}
			})
			implement := h.runner.script
			h.runner.script = func(req Request, n int) (Result, error) {
				if req.Role == RoleUI {
					writeRenders(t, req, map[string]string{"x-80x24.txt": tc.render})
				}
				return implement(req, n)
			}
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			var gate string
			for _, req := range h.runner.requests() {
				if req.Role == RoleGate {
					gate = req.Brief
				}
			}
			if gate == "" {
				t.Fatal("no gate role ran")
			}
			if !reflect.DeepEqual(rec.Card.Unrendered, tc.want) {
				t.Errorf("card.Unrendered = %q, want %q", rec.Card.Unrendered, tc.want)
			}
			_, section, ok := strings.Cut(gate, "\n## "+title+"\n")
			if ok != (tc.want != nil) {
				t.Fatalf("gate section present = %t, want %t:\n%s", ok, tc.want != nil, gate)
			}
			if !ok {
				return
			}
			section, _, _ = strings.Cut(section, "\n## ")
			if !strings.Contains(section, `"`+missing+`"`) || strings.Contains(section, shown) {
				t.Errorf("section must quote only %q:\n%s", missing, section)
			}
			if !strings.Contains(section, "advisory") {
				t.Errorf("section does not say it is advisory:\n%s", section)
			}
		})
	}
}

func TestAddedFixtureNames(t *testing.T) {
	diff := "diff --git a/internal/cli/render_test.go b/internal/cli/render_test.go\n" +
		"+++ b/internal/cli/render_test.go\n" +
		"@@ -40,0 +41,2 @@\n" +
		"+\t\t{name: \"daemon-restart\", text: renderDaemonRestart},\n" +
		"+\t\t{name: \"wait-two\", text: renderWaitTwo},\n" +
		"-\t\t{name: \"removed-one\", text: renderRemoved},\n" +
		" \t\t{name: \"context-one\", text: renderContext},\n" +
		"+\t\tname := \"not-a-table-row\"\n"
	want := []string{"daemon-restart", "wait-two"}
	if got := addedFixtureNames(diff); !reflect.DeepEqual(got, want) {
		t.Errorf("addedFixtureNames = %q, want %q", got, want)
	}
	if got := addedFixtureNames("-\t\t{name: \"removed-one\", text: x},\n \t\t{name: \"context-one\", text: y},\n"); len(got) != 0 {
		t.Errorf("addedFixtureNames of removed and context lines = %q, want none", got)
	}
}

// pathLine returns the line of a section body that starts with the path's bullet.
func pathLine(body, path string) string {
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, "- `"+path+"`") {
			return l
		}
	}
	return ""
}

func TestCLIFixturesSectionFlagsAddedOutputNoFixtureShows(t *testing.T) {
	cli, plain := "internal/cli/cli.go", "internal/cli/specdraft.go"
	change := cliChange{Added: map[string][]string{cli: {"ork: waiting for the daemon to restart", "the daemon did not answer at"}}}
	body := cliFixturesSection([]string{cli, plain}, change, cliRenderFixtureFiles).Body
	line := pathLine(body, cli)
	if !strings.HasPrefix(line, "- `"+cli+"`: none") {
		t.Fatalf("the line for %s does not start with none: %q", cli, line)
	}
	for _, want := range []string{`"ork: waiting for the daemon to restart"`, `"the daemon did not answer at"`, "adds no render fixture", "mapped by file", "Candidate fixture case", "renderViews", "[later] finding"} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q: %s", want, line)
		}
	}
	mapped := strings.Join(cliFixturesFor(cliRenderFixtureFiles, cli), ",")
	if !strings.Contains(mapped, "help") {
		t.Fatalf("the table maps %s to %q, want it to include help", cli, mapped)
	}
	i := strings.Index(line, mapped)
	if i < 0 {
		t.Fatalf("line lacks the file-mapped names %s: %s", mapped, line)
	}
	if !strings.Contains(line[:i], "mapped by file") {
		t.Errorf("the mapped names are not inside a mapped-by-file clause: %s", line)
	}
	if strings.HasPrefix(line, "- `"+cli+"`: "+mapped) {
		t.Errorf("the line is the bare mapped list: %s", line)
	}
	if !strings.Contains(line, "beside "+mapped) {
		t.Errorf("the candidate row does not sit beside the mapped fixtures: %s", line)
	}
	// A path with no added fragments keeps its plain mapped line, with no candidate sentence.
	if got, want := pathLine(body, plain), "- `"+plain+"`: spec-draft,spec-draft-apply"; got != want {
		t.Errorf("the line for %s is %q, want %q", plain, got, want)
	}
}

func TestCLIFixturesSectionSuggestsFixtureName(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		table []CLIFixtureSource
		want  string
	}{
		{name: "unmapped file", path: "internal/cli/ai.go", table: nil, want: "ai-output"},
		{name: "underscore to hyphen", path: "internal/cli/status_summary.go", table: cliRenderFixtureFiles, want: "status-summary-output"},
		{name: "taken by another file", path: "internal/cli/ai.go", table: []CLIFixtureSource{{Fixture: "ai-output", Files: []string{"internal/cli/other.go"}}}, want: "ai-output-2"},
		{name: "taken twice", path: "internal/cli/ai.go", table: []CLIFixtureSource{{Fixture: "ai-output", Files: []string{"internal/cli/other.go"}}, {Fixture: "ai-output-2", Files: []string{"internal/cli/other.go"}}}, want: "ai-output-3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			change := cliChange{Added: map[string][]string{tc.path: {"a new output string"}}}
			line := pathLine(cliFixturesSection([]string{tc.path}, change, tc.table).Body, tc.path)
			row := "a new `{name: \"" + tc.want + "\", ...}` row"
			if !strings.Contains(line, row) {
				t.Errorf("candidate row lacks %q: %s", row, line)
			}
			if !strings.Contains(line, "the pass names it, with the suggested fixture name `"+tc.want+"`, as a [later] finding") {
				t.Errorf("later sentence lacks suggested fixture name %q: %s", tc.want, line)
			}
		})
	}
}

// A path with a new fixture gets no candidate fixture case (S1372).
// ork:passes-on-base
func TestCLIFixturesSectionNamesNewFixtures(t *testing.T) {
	cli := "internal/cli/cli.go"
	change := cliChange{
		Added:       map[string][]string{cli: {"ork: waiting for the daemon to restart"}},
		NewFixtures: []string{"daemon-restart"},
	}
	body := cliFixturesSection([]string{cli}, change, cliRenderFixtureFiles).Body
	for _, want := range []string{"daemon-restart", "internal/cli/render_test.go", "does not list", "-render-fixture daemon-restart"} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
	if got, want := pathLine(body, cli), "- `"+cli+"`: "+strings.Join(cliFixturesFor(cliRenderFixtureFiles, cli), ","); got != want {
		t.Errorf("the line for %s is %q, want the plain mapped line %q", cli, got, want)
	}
	if strings.Contains(pathLine(body, cli), "none") {
		t.Errorf("a path with a new fixture is flagged none:\n%s", body)
	}
	if strings.Contains(body, "Candidate fixture case") {
		t.Errorf("a path with a new fixture names a candidate fixture case:\n%s", body)
	}
	// Two new fixtures are comma-joined with no space.
	change.NewFixtures = []string{"daemon-restart", "wait-two"}
	if body := cliFixturesSection([]string{cli}, change, cliRenderFixtureFiles).Body; !strings.Contains(body, "daemon-restart,wait-two") {
		t.Errorf("section does not join two new fixtures with a comma:\n%s", body)
	}
	// No new fixture adds no such sentence.
	if body := cliFixturesSection([]string{cli}, cliChange{}, cliRenderFixtureFiles).Body; strings.Contains(body, "render_test.go") {
		t.Errorf("section names render_test.go without a new fixture:\n%s", body)
	}
}

// A changed render_test.go gets no candidate fixture case (S1372).
// ork:passes-on-base
func TestCLIFixturesSectionDoesNotFlagWhenRenderTestChanged(t *testing.T) {
	cli := "internal/cli/cli.go"
	change := cliChange{Added: map[string][]string{cli: {"ork: waiting for the daemon to restart"}}, RenderTestChanged: true}
	body := cliFixturesSection([]string{cli}, change, cliRenderFixtureFiles).Body
	if got, want := pathLine(body, cli), "- `"+cli+"`: "+strings.Join(cliFixturesFor(cliRenderFixtureFiles, cli), ","); got != want {
		t.Errorf("the line for %s is %q, want %q", cli, got, want)
	}
	if strings.Contains(body, "none") {
		t.Errorf("section holds none:\n%s", body)
	}
	if strings.Contains(body, "Candidate fixture case") {
		t.Errorf("a changed render_test.go names a candidate fixture case:\n%s", body)
	}
}

// The table that CLIRenderFixtureFiles returns is a copy: a caller cannot
// change the engine's table.
func TestCLIRenderFixtureFilesReturnsACopy(t *testing.T) {
	first := CLIRenderFixtureFiles()
	first[0].Fixture = "changed"
	first[0].Files[0] = "internal/cli/changed.go"
	second := CLIRenderFixtureFiles()
	if second[0].Fixture == "changed" || second[0].Files[0] == "internal/cli/changed.go" {
		t.Fatalf("a caller changed the table: %+v", second[0])
	}
}

// worktreeRenderFixtureNames reads the quoted names of the worktree's
// renderFixtureNames line in file order, and nil when it cannot (S936).
func TestWorktreeRenderFixtureNames(t *testing.T) {
	write := func(text string) string {
		wt := t.TempDir()
		dir := filepath.Join(wt, "internal", "cli")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "render_test.go"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return wt
	}
	wt := write("// renderFixtureNames are the fixtures that -render-fixture adds beside the five\n// default files (adj 542, owner 2026-11-25).\nvar renderFixtureNames = []string{\"projects-set\", \"api\", \"only-here\"}\n")
	if got, want := worktreeRenderFixtureNames(wt), []string{"projects-set", "api", "only-here"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
	// Only double-quoted strings are names; a raw string is not.
	raw := write("var renderFixtureNames = []string{\"api\", `raw`}\n")
	if got, want := worktreeRenderFixtureNames(raw), []string{"api"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names with a raw string = %q, want %q", got, want)
	}
	for name, wt := range map[string]string{
		"missing file":   t.TempDir(),
		"no such line":   write("package cli\n\nvar otherNames = []string{\"only-here\"}\n"),
		"no quoted name": write("package cli\n\nvar renderFixtureNames = []string{}\n"),
	} {
		if got := worktreeRenderFixtureNames(wt); got != nil {
			t.Errorf("%s: names = %q, want nil", name, got)
		}
	}
}

// worktreeCLIFixtureFiles reads the worktree's cliRenderFixtureFiles table in
// order, and nil when it cannot (S1047).
func TestWorktreeCLIFixtureFiles(t *testing.T) {
	write := func(text string) string {
		wt := t.TempDir()
		dir := filepath.Join(wt, "internal", "engine")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "clifixtures.go"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return wt
	}
	wt := write("package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{\n" +
		"\t{\"status\", []string{\"internal/cli/a.go\"}},\n" +
		"\t{\"only-here\", []string{\"internal/cli/new.go\", \"internal/cli/a.go\"}},\n}\n")
	want := []CLIFixtureSource{
		{Fixture: "status", Files: []string{"internal/cli/a.go"}},
		{Fixture: "only-here", Files: []string{"internal/cli/new.go", "internal/cli/a.go"}},
	}
	if got := worktreeCLIFixtureFiles(wt); !reflect.DeepEqual(got, want) {
		t.Errorf("table = %+v, want %+v", got, want)
	}
	// ork's own file reads as the compiled table, so its shape stays readable.
	if got := worktreeCLIFixtureFiles(filepath.Join("..", "..")); !reflect.DeepEqual(got, cliRenderFixtureFiles) {
		t.Errorf("the repository's table reads as %+v, want the compiled table", got)
	}
	for name, wt := range map[string]string{
		"missing file":     t.TempDir(),
		"does not parse":   write("package engine\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{\n\t{\"status\", []string{\"internal/cli/a.go\"}},\n}\n\nfunc broken( {\n"),
		"no such variable": write("package engine\n\nvar otherFiles = []CLIFixtureSource{\n\t{\"status\", []string{\"internal/cli/a.go\"}},\n}\n"),
		"fixture not a string literal": write("package engine\n\nconst name = \"status\"\n\nvar cliRenderFixtureFiles = []CLIFixtureSource{\n" +
			"\t{\"api\", []string{\"internal/cli/api.go\"}},\n\t{name, []string{\"internal/cli/a.go\"}},\n}\n"),
	} {
		if got := worktreeCLIFixtureFiles(wt); got != nil {
			t.Errorf("%s: table = %+v, want nil", name, got)
		}
	}
}

// cliFixturesSection looks the changed files up in the table it is given, so a
// fixture the worktree's table maps is named for its file (S1047).
func TestCLIFixturesSectionUsesTheWorktreeTable(t *testing.T) {
	path := "internal/cli/new.go"
	table := []CLIFixtureSource{{Fixture: "only-here", Files: []string{path}}}
	body := cliFixturesSection([]string{path}, cliChange{}, table).Body
	if line := pathLine(body, path); !strings.HasSuffix(line, ": only-here") {
		t.Errorf("the line for %s is %q, want it to end with : only-here", path, line)
	}
	body = cliFixturesSection([]string{path}, cliChange{NewFixtures: []string{"only-here"}}, table).Body
	if strings.Contains(body, "ork's table does not list them") {
		t.Errorf("the section says the table does not list a fixture it maps:\n%s", body)
	}
	if !strings.Contains(body, "-render-fixture only-here") {
		t.Errorf("the section does not name -render-fixture only-here:\n%s", body)
	}
}

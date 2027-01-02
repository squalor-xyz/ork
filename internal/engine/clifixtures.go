// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// CLIFixtureSource is one CLI render fixture of TestRenderCLIViews and the
// non-test internal/cli files whose code prints its text (S678, *proposed*;
// adj 714, adj 729). The dashboard pages also name their internal/relayreport
// file (S1100, owner decision 2026-12-04; S1101).
type CLIFixtureSource struct {
	Fixture string
	Files   []string
}

// cliRenderFixtureFiles is the declared table (adj 729, declared-table). It
// lists the fixtures in the order of renderViews in internal/cli/render_test.go;
// each entry names the files found by reading the fixture's render function and
// the command printers it calls. TestCLIRenderFixtureFilesCoverEveryFixture
// keeps it in step with renderViews. A file is listed per fixture, not per
// changed line: the table cannot say which lines a render shows.
var cliRenderFixtureFiles = []CLIFixtureSource{
	{"status", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"status-summary", []string{"internal/cli/status_summary.go", "internal/cli/prompt.go"}},
	{"status-summary-long", []string{"internal/cli/status_summary.go", "internal/cli/prompt.go"}},
	{"show", []string{"internal/cli/show.go"}},
	{"help", []string{"internal/cli/help.go", "internal/cli/cli.go"}},
	{"projects-set", []string{"internal/cli/daemoncmds.go"}},
	{"projects-set-fields", []string{"internal/cli/daemoncmds.go"}},
	{"projects-set-refusals", []string{"internal/cli/daemoncmds.go", "internal/cli/run.go", "internal/cli/launchfmt.go", "internal/cli/prompt.go", "internal/cli/cli.go"}},
	{"projects-show", []string{"internal/cli/daemoncmds.go"}},
	{"wave-start", []string{"internal/cli/wave.go", "internal/cli/run.go", "internal/cli/launchfmt.go"}},
	{"wave-start-finding", []string{"internal/cli/wave.go", "internal/cli/run.go", "internal/cli/launchfmt.go", "internal/cli/prompt.go"}},
	{"matrix-copy-preview", []string{"internal/cli/roles.go"}},
	{"matrix-copy-ask", []string{"internal/cli/roles.go", "internal/cli/prompt.go"}},
	{"matrix-copy-stale-preview", []string{"internal/cli/roles.go", "internal/cli/prompt.go"}},
	{"status-queued-held", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"status-engine", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"summary-real", []string{"internal/cli/status_summary.go", "internal/cli/prompt.go"}},
	{"projects-setup", []string{"internal/cli/daemoncmds.go"}},
	{"fake-reply", []string{"internal/cli/daemoncmds.go"}},
	{"wait-block", []string{"internal/cli/wait.go"}},
	{"wait-lines", []string{"internal/cli/wait.go"}},
	{"wait-stop", []string{"internal/cli/wait.go", "internal/cli/cli.go"}},
	{"wait-wake", []string{"internal/cli/wait.go"}},
	{"status-release-target", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"summary-release-target", []string{"internal/cli/status_summary.go", "internal/cli/prompt.go"}},
	{"spec-draft", []string{"internal/cli/specdraft.go", "internal/cli/prompt.go", "internal/cli/show.go", "internal/cli/run.go", "internal/cli/cli.go"}},
	{"spec-draft-apply", []string{"internal/cli/specdraft.go", "internal/cli/prompt.go", "internal/cli/show.go", "internal/cli/run.go", "internal/cli/cli.go"}},
	{"stats-friction", []string{"internal/cli/stats.go", "internal/cli/wave.go"}},
	{"status-rebuild-building", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"status-rebuild-queued", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"status-rebuild-released", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"api", []string{"internal/cli/api.go", "internal/cli/apimoved.go", "internal/cli/apirunsplit.go", "internal/cli/apiworktree.go"}},
	{"api-tests", []string{"internal/cli/apitests.go"}},
	{"feedback", []string{"internal/cli/feedback.go"}},
	{"stats-score", []string{"internal/cli/stats.go"}},
	{"stats-trial", []string{"internal/cli/stats.go"}},
	{"report-html", []string{"internal/cli/statsreport.go", "internal/cli/dashboard.go"}},
	{"report-live", []string{"internal/cli/statsserve.go", "internal/cli/statsreport.go", "internal/cli/dashboard.go"}},
	{"report-text-400", []string{"internal/cli/statsreport.go", "internal/cli/dashboard.go"}},
	{"stats-usage", []string{"internal/cli/stats.go"}},
	{"dashboard-html", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-live", []string{"internal/cli/dashboard.go", "internal/cli/statsserve.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-text", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-text-400", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-partial-text", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-empty-text", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-static", []string{"internal/cli/dashboard.go", "internal/relayreport/dashboard.go"}},
	{"dashboard-run-detail", []string{"internal/relayreport/rundetail.go"}},
	{"dashboard-help", []string{"internal/cli/help.go", "internal/cli/cli.go", "internal/cli/dashboard.go"}},
	{"auto-status", []string{"internal/cli/auto.go"}},
	{"auto-pass", []string{"internal/cli/auto.go"}},
	{"handoff-resume", []string{"internal/cli/handoff.go"}},
	{"handoff-note", []string{"internal/cli/handoff.go"}},
	{"handoff-save", []string{"internal/cli/handoff.go"}},
	{"status-daemon-path", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"projects-show-check-tools", []string{"internal/cli/daemoncmds.go"}},
	{"projects-show-no-daemon-path", []string{"internal/cli/daemoncmds.go"}},
	{"refile", []string{"internal/cli/refile.go"}},
	{"settings", []string{"internal/cli/settings.go"}},
	{"daemon-status", []string{"internal/cli/daemonstatus.go"}},
	{"api-pyinspect", []string{"internal/cli/api.go", "internal/cli/apipy.go"}},
	{"api-spec-no-decision-log", []string{"internal/cli/api.go"}},
	{"dismiss", []string{"internal/cli/run.go"}},
	{"retry-local-chain", []string{"internal/cli/run.go"}},
	{"api-color", []string{"internal/cli/apicolor.go", "internal/cli/api.go"}},
	{"ai-tick-skill", []string{"internal/cli/ai.go"}},
	{"api-refs-guards", []string{"internal/cli/api.go"}},
	{"api-moved", []string{"internal/cli/apimoved.go"}},
}

// CLIRenderFixtureFiles returns a copy of the table, so a caller cannot change
// the engine's own.
func CLIRenderFixtureFiles() []CLIFixtureSource {
	out := make([]CLIFixtureSource, len(cliRenderFixtureFiles))
	for i, entry := range cliRenderFixtureFiles {
		out[i] = CLIFixtureSource{Fixture: entry.Fixture, Files: slices.Clone(entry.Files)}
	}
	return out
}

// cliRenderTestPath is the file whose renderViews hold the CLI fixtures.
const cliRenderTestPath = "internal/cli/render_test.go"

// defaultRenderFixtureNames is the UI brief's list of -render-fixture names
// when the worktree's renderFixtureNames cannot be read (S936, *proposed*).
var defaultRenderFixtureNames = []string{"projects-set", "projects-set-fields", "projects-set-refusals", "projects-show", "wave-start", "status-queued-held", "status-engine", "summary-real", "projects-setup", "fake-reply", "matrix-copy-preview", "matrix-copy-ask", "matrix-copy-stale-preview", "wave-start-finding", "wait-block", "wait-lines", "wait-stop", "wait-wake", "status-release-target", "summary-release-target", "spec-draft", "spec-draft-apply", "stats-friction", "status-rebuild-building", "status-rebuild-queued", "status-rebuild-released", "api", "api-tests", "feedback", "stats-usage", "stats-score", "stats-trial", "report-html", "report-live", "report-text-400", "dashboard-html", "dashboard-live", "dashboard-text", "dashboard-text-400", "dashboard-static", "dashboard-run-detail", "dashboard-help", "auto-status", "auto-pass", "handoff-resume", "handoff-note", "status-daemon-path", "projects-show-check-tools", "projects-show-no-daemon-path", "refile", "dashboard-partial-text", "dashboard-empty-text", "settings", "daemon-status", "api-pyinspect", "api-spec-no-decision-log", "dismiss", "retry-local-chain", "api-color", "handoff-save", "ai-tick-skill", "api-refs-guards", "api-moved"}

// renderFixtureNamesLine starts the line in cliRenderTestPath that lists the
// fixtures -render-fixture accepts beside the five default files.
const renderFixtureNamesLine = "var renderFixtureNames = []string{"

// worktreeRenderFixtureNames returns the quoted names on the first line of the
// worktree's cliRenderTestPath that starts with renderFixtureNamesLine, in
// order, so the UI brief names the fixtures -render-fixture accepts there
// (S936, *proposed*). It returns nil when the file cannot be read, the line is
// missing or the line holds no names.
func worktreeRenderFixtureNames(worktree string) []string {
	b, err := clirun.ReadRegularFile(filepath.Join(worktree, filepath.FromSlash(cliRenderTestPath)))
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, renderFixtureNamesLine) {
			continue
		}
		var names []string
		for _, lit := range goStringLiteral.FindAllString(line, -1) {
			if !strings.HasPrefix(lit, `"`) {
				continue
			}
			name, err := strconv.Unquote(lit)
			if err != nil {
				continue
			}
			names = append(names, name)
		}
		return names
	}
	return nil
}

// cliFixturesPath is the file that holds cliRenderFixtureFiles.
const cliFixturesPath = "internal/engine/clifixtures.go"

// CLIFixturePathAllowed reports whether cliRenderFixtureFiles may list file: a
// non-test .go file directly under internal/cli or internal/relayreport (S1178,
// *proposed*). It does not check that the file exists, because a slice may
// create it. TestCLIRenderFixtureFilesCoverEveryFixture and the spec check share
// this rule.
func CLIFixturePathAllowed(file string) bool {
	dir, base := path.Split(file)
	return (dir == "internal/cli/" || dir == "internal/relayreport/") && strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go")
}

// worktreeCLIFixtureFiles returns the cliRenderFixtureFiles table of the
// worktree's cliFixturesPath, in order, so the UI brief maps a changed file to
// the fixtures the slice itself maps there (S1047, *proposed*). Each entry must
// be an unkeyed {"fixture", []string{"file", ...}} of string literals. It
// returns nil when the file cannot be read or parsed, has no such variable, or
// holds an entry of any other shape.
func worktreeCLIFixtureFiles(worktree string) []CLIFixtureSource {
	b, err := clirun.ReadRegularFile(filepath.Join(worktree, filepath.FromSlash(cliFixturesPath)))
	if err != nil {
		return nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), cliFixturesPath, b, 0)
	if err != nil {
		return nil
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != "cliRenderFixtureFiles" || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.CompositeLit)
				if !ok {
					return nil
				}
				return fixtureSourcesOf(lit)
			}
		}
	}
	return nil
}

// fixtureSourcesOf reads the entries of the table's composite literal, or nil
// when any entry is not an unkeyed {"fixture", []string{"file", ...}}.
func fixtureSourcesOf(table *ast.CompositeLit) []CLIFixtureSource {
	var out []CLIFixtureSource
	for _, elt := range table.Elts {
		entry, ok := elt.(*ast.CompositeLit)
		if !ok || len(entry.Elts) != 2 {
			return nil
		}
		fixture, ok := stringLit(entry.Elts[0])
		if !ok {
			return nil
		}
		list, ok := entry.Elts[1].(*ast.CompositeLit)
		if !ok {
			return nil
		}
		var files []string
		for _, f := range list.Elts {
			file, ok := stringLit(f)
			if !ok {
				return nil
			}
			files = append(files, file)
		}
		out = append(out, CLIFixtureSource{Fixture: fixture, Files: files})
	}
	return out
}

// stringLit returns the value of a string literal expression.
func stringLit(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// cliChange is what the slice's diff adds to internal/cli (S737, *proposed*):
// the output fragments added to each changed CLI source path, the fixture names
// the slice adds to renderViews, and whether it changes render_test.go at all.
// The zero value is a diff that could not be read.
type cliChange struct {
	Added             map[string][]string
	NewFixtures       []string
	RenderTestChanged bool
}

// maxAddedFragments caps the fragments kept per path.
const maxAddedFragments = 6

// minFragmentBytes is the shortest fragment kept: a shorter one is too common
// to say whether a render shows it.
const minFragmentBytes = 8

// outputCallMarkers are the substrings that make an added line one that prints
// or builds output.
var outputCallMarkers = []string{"Fprint", "Print", "Errorf", "Sprintf", "errors.New", "WriteString"}

var (
	goStringLiteral = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`")
	formatVerb      = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)
	fixtureNameRow  = regexp.MustCompile(`^\+\s*\{name:\s*"([a-z0-9][a-z0-9-]*)"`)
)

// addedOutputFragments returns the verb-free text fragments of the string
// literals on the added lines of a `git diff -U0` that call a print or error
// function, in order, without duplicates (S737, *proposed*). It is static: it
// says which text the diff adds, not whether the program prints it.
func addedOutputFragments(diff string) []string {
	var out []string
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
			continue
		}
		code := line[1:]
		if strings.HasPrefix(strings.TrimSpace(code), "//") {
			continue
		}
		if !slices.ContainsFunc(outputCallMarkers, func(m string) bool { return strings.Contains(code, m) }) {
			continue
		}
		for _, lit := range goStringLiteral.FindAllString(code, -1) {
			text, err := strconv.Unquote(lit)
			if err != nil {
				continue
			}
			for _, part := range formatVerb.Split(text, -1) {
				for _, piece := range strings.Split(part, "\n") {
					piece = strings.TrimSpace(piece)
					if len(piece) < minFragmentBytes || !strings.ContainsFunc(piece, unicode.IsLetter) || slices.Contains(out, piece) {
						continue
					}
					out = append(out, piece)
					if len(out) == maxAddedFragments {
						return out
					}
				}
			}
		}
	}
	return out
}

// addedFixtureNames returns the fixture names of the `{name: "NAME", ...}` rows
// a diff of render_test.go adds, in order (S737, *proposed*).
func addedFixtureNames(diff string) []string {
	var names []string
	for _, line := range strings.Split(diff, "\n") {
		if m := fixtureNameRow.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// allLinesAdded turns a file's text into diff text that adds every line, for a
// new file the diff does not show.
func allLinesAdded(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = "+" + l
	}
	return strings.Join(lines, "\n")
}

// unrenderedFragments returns each fragment of added that no render text holds,
// by path in sorted order and then in fragment order, each once (S1831,
// *proposed*). With no render text it returns nil: there is nothing to search.
func unrenderedFragments(added map[string][]string, renders []string) []string {
	if len(renders) == 0 {
		return nil
	}
	var out []string
	for _, path := range slices.Sorted(maps.Keys(added)) {
		for _, f := range added[path] {
			shown := slices.ContainsFunc(renders, func(text string) bool { return strings.Contains(text, f) })
			if !shown && !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}

// cliChangeFor reads what the slice's diff adds to the changed CLI source paths
// and to render_test.go (S737, *proposed*). A diff that cannot be read gives the
// zero cliChange, and no pause: the section is then built as it was before S737.
func (e *Engine) cliChangeFor(ctx context.Context, rec runrec.Record, cliPaths []string) cliChange {
	mergeBase, changed, err := e.branchChange(ctx, rec)
	if err != nil {
		return cliChange{}
	}
	var change cliChange
	for _, path := range cliPaths {
		if !slices.Contains(changed, path) {
			continue
		}
		diff, err := e.gitRead(ctx, rec.Worktree, "diff", "-U0", "--no-renames", "--no-relative", mergeBase, "--", path)
		if err != nil {
			continue
		}
		if strings.TrimSpace(diff) == "" {
			// An untracked new file has no diff: every line of it is added.
			b, err := clirun.ReadRegularFile(filepath.Join(rec.Worktree, filepath.FromSlash(path)))
			if err != nil {
				continue
			}
			diff = allLinesAdded(string(b))
		}
		if fragments := addedOutputFragments(diff); len(fragments) > 0 {
			if change.Added == nil {
				change.Added = map[string][]string{}
			}
			change.Added[path] = fragments
		}
	}
	if diff, err := e.gitRead(ctx, rec.Worktree, "diff", "-U0", "--no-renames", "--no-relative", mergeBase, "--", cliRenderTestPath); err == nil {
		change.NewFixtures = addedFixtureNames(diff)
		change.RenderTestChanged = slices.Contains(changed, cliRenderTestPath)
	}
	return change
}

// cliFixturesFor returns the fixtures whose files include path, in the order of
// table. A path no fixture lists gives none.
func cliFixturesFor(table []CLIFixtureSource, path string) []string {
	var names []string
	for _, entry := range table {
		if slices.Contains(entry.Files, path) {
			names = append(names, entry.Fixture)
		}
	}
	return names
}

// cliFixturesSection is the UI round's section that names, for each changed
// internal/cli source file, the render fixtures that print it, or says that
// none does (S678; decided in adj 714 and adj 729, declared table). From the
// diff (S737, *proposed*, merging S749 and S752) it names the fixtures the slice adds, which
// the table cannot list, and flags a path that adds output strings when the
// slice adds no fixture and leaves render_test.go as it is: no fixture is then
// known to print them. The flag is advisory; the pass still renders and searches.
// It looks each path up in table, the worktree's table when it can be read
// (S1047, *proposed*), and says the table maps the new fixtures when it lists
// every one of them.
func cliFixturesSection(paths []string, change cliChange, table []CLIFixtureSource) BriefSection {
	var b strings.Builder
	b.WriteString("The fixtures below print the output of each changed file; render them with `-render-fixture NAME[,NAME...]`, and check whether a render shows each changed output line.\n")
	if len(change.NewFixtures) > 0 {
		names := strings.Join(change.NewFixtures, ",")
		listed := "ork's table does not list them: render them with"
		if tableListsAll(table, change.NewFixtures) {
			listed = "The worktree's table maps them below; render them with"
		}
		b.WriteString("\nThe slice adds these render fixtures in `" + cliRenderTestPath + "`: " + names + ". " + listed + " `-render-fixture " + names + "`.\n")
	}
	flag := len(change.NewFixtures) == 0 && !change.RenderTestChanged
	for _, path := range paths {
		b.WriteString("\n- `" + path + "`: ")
		names := cliFixturesFor(table, path)
		if fragments := change.Added[path]; flag && len(fragments) > 0 {
			quoted := make([]string, len(fragments))
			for i, f := range fragments {
				quoted[i] = strconv.Quote(f)
			}
			mapped := "Fixtures mapped by file in ork's table: none."
			beside := ""
			if len(names) > 0 {
				mapped = "Fixtures mapped by file in ork's table: " + strings.Join(names, ",") + "; none is known to print them."
				beside = ", beside " + strings.Join(names, ",")
			}
			suggested := suggestedFixtureName(path, table)
			candidate := "Candidate fixture case: a new `{name: \"" + suggested + "\", ...}` row in `renderViews` in `" + cliRenderTestPath + "`" + beside + " that prints these strings, so the approval card shows them; the pass names it, with the suggested fixture name `" + suggested + "`, as a [later] finding, and writes no render for it."
			b.WriteString("none. The diff adds the output strings " + strings.Join(quoted, ", ") + ". It adds no render fixture and does not change `" + cliRenderTestPath + "`, so no fixture is known to print them. " + mapped + " The pass renders the mapped fixtures, searches each text for each string, and names every string no render shows in its report. " + candidate)
			continue
		}
		if len(names) > 0 {
			b.WriteString(strings.Join(names, ","))
			continue
		}
		b.WriteString("none. No fixture prints this file's output, so the pass names the changed output lines that no render shows in its report, and writes no render for them.")
	}
	return BriefSection{Title: uiCLIFixturesTitle, Body: b.String()}
}

// unrenderedSection is the gate brief's warning that names the output strings
// no UI-pass render shows (S1831, *proposed*). It changes no gate criterion.
func unrenderedSection(missing []string) BriefSection {
	var b strings.Builder
	b.WriteString("The diff adds these output strings to `internal/cli` source, and no render of the UI pass shows them:\n")
	for _, f := range missing {
		b.WriteString("\n- " + strconv.Quote(f))
	}
	b.WriteString("\n\nCheck them through the tests, and name any that is not verified in your report. This warning is advisory: the gate's criteria do not change.")
	return BriefSection{Title: "CLI output no render shows", Body: b.String()}
}

// suggestedFixtureName builds a fixture name from file (S1772): its base
// name without .go, lower case, underscores turned into hyphens, with
// -output appended, then -2, -3, ... while a fixture in table has it.
func suggestedFixtureName(file string, table []CLIFixtureSource) string {
	base := strings.TrimSuffix(path.Base(file), ".go")
	base = strings.ReplaceAll(strings.ToLower(base), "_", "-")
	candidate := base + "-output"
	for n := 2; tableListsAll(table, []string{candidate}); n++ {
		candidate = base + "-output-" + strconv.Itoa(n)
	}
	return candidate
}

// tableListsAll reports whether every name is a fixture of table.
func tableListsAll(table []CLIFixtureSource, names []string) bool {
	for _, name := range names {
		if !slices.ContainsFunc(table, func(entry CLIFixtureSource) bool { return entry.Fixture == name }) {
			return false
		}
	}
	return true
}

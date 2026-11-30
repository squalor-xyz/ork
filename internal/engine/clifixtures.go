// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"slices"
	"strings"
)

// CLIFixtureSource is one CLI render fixture of TestRenderCLIViews and the
// non-test internal/cli files whose code prints its text (S678, *proposed*;
// adj 714, adj 729).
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
	{"projects-set-refusals", []string{"internal/cli/daemoncmds.go", "internal/cli/run.go", "internal/cli/launchfmt.go", "internal/cli/prompt.go", "internal/cli/cli.go"}},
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
	{"status-release-target", []string{"internal/cli/daemoncmds.go", "internal/cli/statusfmt.go"}},
	{"summary-release-target", []string{"internal/cli/status_summary.go", "internal/cli/prompt.go"}},
	{"spec-draft", []string{"internal/cli/specdraft.go", "internal/cli/prompt.go", "internal/cli/show.go", "internal/cli/run.go", "internal/cli/cli.go"}},
	{"spec-draft-apply", []string{"internal/cli/specdraft.go", "internal/cli/prompt.go", "internal/cli/show.go", "internal/cli/run.go", "internal/cli/cli.go"}},
	{"stats-friction", []string{"internal/cli/stats.go", "internal/cli/wave.go"}},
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

// cliFixturesFor returns the fixtures whose files include path, in the table's
// order. A path no fixture lists gives none.
func cliFixturesFor(path string) []string {
	var names []string
	for _, entry := range cliRenderFixtureFiles {
		if slices.Contains(entry.Files, path) {
			names = append(names, entry.Fixture)
		}
	}
	return names
}

// cliFixturesSection is the UI round's section that names, for each changed
// internal/cli source file, the render fixtures that print it, or says that
// none does (S678, *proposed*; adj 714, adj 729).
func cliFixturesSection(paths []string) BriefSection {
	var b strings.Builder
	b.WriteString("The fixtures below print the output of each changed file; render them with `-render-fixture NAME[,NAME...]`, and check whether a render shows each changed output line.\n")
	for _, path := range paths {
		b.WriteString("\n- `" + path + "`: ")
		if names := cliFixturesFor(path); len(names) > 0 {
			b.WriteString(strings.Join(names, ","))
			continue
		}
		b.WriteString("none. No fixture prints this file's output, so the pass names the changed output lines that no render shows in its report, and writes no render for them.")
	}
	return BriefSection{Title: uiCLIFixturesTitle, Body: b.String()}
}

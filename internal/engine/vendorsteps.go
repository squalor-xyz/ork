// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"regexp"
	"slices"
	"strings"
)

// vendorCommand matches a backticked span that starts with a vendor CLI
// word followed by a space or the closing backtick (S850, adj 871).
var vendorCommand = regexp.MustCompile("`(?:claude|claude-local|codex|codex-local|grok|grok-local)(?: [^`]*)?`")

// vendorCommandLines returns each trimmed non-empty line of an Implement body
// that names a backticked vendor CLI command, in order.
func vendorCommandLines(implement string) []string {
	var out []string
	for _, line := range strings.Split(implement, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && vendorCommand.MatchString(line) {
			out = append(out, line)
		}
	}
	return out
}

// vendorStepsSection is the brief's Vendor CLI steps section for the spec
// check and spec draft (adj 871, `spec.vendor-command-step`): one `- ID: LINE`
// per line, IDs sorted, then the advice. It is nil when no list has a line.
func vendorStepsSection(lines map[string][]string) *BriefSection {
	var ids []string
	for id, l := range lines {
		if len(l) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, l := range lines[id] {
			b.WriteString("- " + id + ": " + l + "\n")
		}
	}
	b.WriteString("\nThese Implement lines name a vendor CLI command. The implementer's allowlist cannot run vendor CLIs (adj 851, adj 871). For each line, decide whether the step must run the command. If it must, the slice is not ready: ask that the orchestrator run the command outside the role and save its output under testdata/ or in the slice, and that the step read the saved output instead. A line that only names the command is fine. This list is advisory.")
	return &BriefSection{Title: "Vendor CLI steps", Body: b.String()}
}

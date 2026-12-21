// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// fakedToolEnvWord matches a leading NAME=value word of a command.
var fakedToolEnvWord = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*=")

// fakedToolFindings lists each multi-word backticked span of a Failing tests
// entry that names requireCheckCommands and whose program is not go or gofmt
// (S1310). That harness fakes only go and gofmt on PATH, so any other program
// runs for real in the test. Leading NAME=value words are skipped to find the
// program. Each distinct span is listed once. The list is advisory. It is nil
// when nothing is found.
func fakedToolFindings(raw string) []string {
	var findings []string
	seen := map[string]bool{}
	for _, entry := range checklistEntries(sliceChecklistSections(raw)["Failing tests"]) {
		if !strings.Contains(entry, "requireCheckCommands") {
			continue
		}
		for _, match := range backticked.FindAllStringSubmatch(entry, -1) {
			span := match[1]
			words := strings.Fields(span)
			if len(words) < 2 {
				continue
			}
			i := 0
			for i < len(words) && fakedToolEnvWord.MatchString(words[i]) {
				i++
			}
			if i == len(words) {
				continue
			}
			program := words[i]
			if program == "go" || program == "gofmt" || seen[span] {
				continue
			}
			seen[span] = true
			findings = append(findings, fmt.Sprintf("- `%s` runs `%s` for real in `requireCheckCommands`, whose harness fakes only `go` and `gofmt`.", span, program))
		}
	}
	return findings
}

// fakedToolSection is the spec-check brief's Faked tools in Check harness
// section (S1310): one line per finding, by slice id. It is nil when no slice
// has a finding.
func fakedToolSection(findings map[string][]string) *BriefSection {
	var ids []string
	for id, list := range findings {
		if len(list) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, finding := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(finding, "- ") + "\n")
		}
	}
	b.WriteString("\n`requireCheckCommands` fakes only `go` and `gofmt` on PATH. Any other command in it runs on the real host, so a planned test that sends one through it runs that program for real. The implementer should read the parsed list (as `TestCheckCommandsSkipBacktickedWordsInExpectedOutput` does) or fake the tool. For each line above, write a Finding: line after the slice's Ready: that names the test's command to fake or to replace. This list is advisory.")
	return &BriefSection{Title: "Faked tools in Check harness", Body: b.String()}
}

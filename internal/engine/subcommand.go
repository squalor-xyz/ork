// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

var subcommandWord = regexp.MustCompile(`^[a-z][a-z-]*$`)

// MissingSubcommandWarnings probes the subcommand words of each slicer and adj
// Check command with --help, one word at a time, and warns when a probe exits
// non-zero (adj 1637). A probe that cannot run adds no warning. *Proposed*.
func MissingSubcommandWarnings(ctx context.Context, raw, dir string) []string {
	var warnings []string
	for _, entry := range checkBodyCommands(sliceChecklistSections(raw)["Check"]) {
		for _, words := range simpleCommands(entry.command) {
			if warning, ok := probeSubcommand(ctx, entry.command, words, dir); ok {
				warnings = append(warnings, warning)
			}
		}
	}
	return warnings
}

func probeSubcommand(ctx context.Context, entry string, words []shellWord, dir string) (string, bool) {
	i := 0
	for i < len(words) && assignmentPrefix.MatchString(words[i].text) {
		i++
	}
	if i >= len(words) || (words[i].text != "slicer" && words[i].text != "adj") || words[i].dynamic {
		return "", false
	}
	tool := words[i].text
	depth := 2
	if tool == "adj" {
		depth = 1
	}
	var sub []string
	for j := i + 1; j < len(words) && len(sub) < depth; j++ {
		if words[j].quoted || words[j].dynamic || !subcommandWord.MatchString(words[j].text) {
			break
		}
		sub = append(sub, words[j].text)
	}
	if len(sub) == 0 {
		return "", false
	}
	for k := 1; k <= len(sub); k++ {
		args := append(append([]string{}, sub[:k]...), "--help")
		_, err := clirun.Run(ctx, clirun.Call{Bin: tool, Args: args, Dir: dir, Timeout: 10 * time.Second})
		if err == nil {
			continue
		}
		var exitErr *clirun.ExitError
		if !errors.As(err, &exitErr) {
			return "", false
		}
		return fmt.Sprintf("Check entry %q: %s has no subcommand %q (%s %s --help exited %d)", entry, tool, strings.Join(sub[:k], " "), tool, strings.Join(sub[:k], " "), exitErr.Result.ExitCode), true
	}
	return "", false
}

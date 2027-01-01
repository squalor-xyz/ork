// SPDX-License-Identifier: GPL-3.0-or-later

// Package roles holds ork's role prompts. They are embedded in the binary and
// canonical (roles.prompts), seeded from slicer's relay contract and written
// for a role that ork launches headless, with no orchestrator agent.
//
// Placeholders. A prompt holds {{name}} tokens that the engine fills when it
// builds a role's brief (S04). This package returns the prompt text with the
// tokens unfilled. The set is closed:
//
//	{{slice_id}}    the slice id, for example S10; the spec check gets the ids of
//	                its batch, comma-separated
//	{{worktree}}    the absolute path of the slice worktree
//	{{temp_dir}}    the role's own temp directory
//	{{report_path}} the file where the role writes its final report
//
// Every prompt names {{report_path}} and {{temp_dir}}. The UI prompt also uses
// {{renders_dir}}, the stable run asset path independent of process TMPDIR.
package roles

import (
	"embed"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed prompts/*.md
var promptFS embed.FS

// localSystem is ork's own system prompt for a claude-local role (S364,
// adj 351, *proposed*). It is not a role prompt: it replaces Claude Code's
// default system prompt, and the role prompt stays the user message. It holds
// no placeholders and is under 2,000 characters.
//
//go:embed prompts/local-system.md
var localSystem string

// LocalSystemPrompt returns ork's own system prompt for a claude-local role.
func LocalSystemPrompt() string { return localSystem }

// carve is the spec check row's task when a local implementer's slice above
// size S is cut into slivers (S359, *proposed*). It is not a role: ork briefs
// it as the spec-check role, and its placeholders are the closed set above.
//
//go:embed prompts/carve.md
var carve string

// CarvePrompt returns the carve prompt, with its placeholders unfilled.
func CarvePrompt() string { return carve }

// help is the prompt of the read-only role that answers a local role's one
// question (S1921). Like carve, it is not in names.
//
//go:embed prompts/help.md
var help string

// HelpPrompt returns the help prompt, with its placeholders unfilled.
func HelpPrompt() string { return help }

// ContractVersion is the version of slicer's relay contract that the prompts
// are written against. It matches each prompt's first line. ork accepts the
// versions in AcceptedContracts, which include this one.
const ContractVersion = 13

// names lists the roles. lead and part are the roles of a split run (S61,
// *proposed*): the lead is the one implementer of the slice, and a part
// changes only its own files and runs no slicer command that writes.
//
// spec-draft is the read-only role that proposes a slice's spec sections for
// the owner to approve one by one (S179, scope.spec-drafting).
var names = []string{"implementer", "reviewer", "gate", "architect", "ui", "spec-check", "lead", "part", "spec-draft"}

// Names returns the role names, in the order ork lists them.
func Names() []string { return slices.Clone(names) }

// Prompt returns the embedded prompt of the named role, with its placeholders
// unfilled. An unknown name is an error that names it.
func Prompt(name string) (string, error) {
	if !slices.Contains(names, name) {
		return "", fmt.Errorf("unknown role %q", name)
	}
	b, err := promptFS.ReadFile("prompts/" + name + ".md")
	if err != nil {
		return "", fmt.Errorf("role %q: %w", name, err)
	}
	return string(b), nil
}

// localImplementer is the claude-local implementer's own role prompt (S1245,
// *proposed*): the rules, the local Work steps, the owner question block and
// the report shape in at most 5,500 bytes, with rare cases as one-line rules.
// It is not a role; Prompt does not return it.
//
//go:embed prompts/implementer-local.md
var localImplementer string

// LocalImplementerPrompt returns the claude-local implementer's role prompt
// (S1245), with its placeholders unfilled. The error return is kept so
// callers do not change; it is always nil.
func LocalImplementerPrompt() (string, error) { return localImplementer, nil }

// acceptedContracts is the owner-decided supported set: v12 and v13.
// v11 is dropped (adj 470, boundary.contract-set, decided 2026-11-18;
// supersedes adj 326).
var acceptedContracts = []int{12, 13}

// AcceptedContracts returns the relay contract versions ork supports
// (boundary.contract).
func AcceptedContracts() []int { return slices.Clone(acceptedContracts) }

// ContractAccepted reports whether v is in the accepted set.
func ContractAccepted(v int) bool { return slices.Contains(acceptedContracts, v) }

// contractLine matches the first line of `slicer ai relay`.
var contractLine = regexp.MustCompile(`^Contract: relay v(\d+)\s*$`)

// CheckContractLine parses the first line of `slicer ai relay` and checks the
// version against the accepted set. It returns the version found, even when
// that version is refused, and 0 when the line is not a contract line.
func CheckContractLine(line string) (int, error) {
	m := contractLine.FindStringSubmatch(line)
	if m == nil {
		return 0, errors.New("the first line of `slicer ai relay` is not a contract line")
	}
	v, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, errors.New("the first line of `slicer ai relay` is not a contract line")
	}
	if !ContractAccepted(v) {
		return v, fmt.Errorf("ork accepts relay %s and slicer prints v%d", AcceptedContractsPhrase(), v)
	}
	return v, nil
}

// AcceptedContractsPhrase returns the accepted versions as a readable list.
func AcceptedContractsPhrase() string { return ContractsPhrase(acceptedContracts) }

// acceptedAdjContracts is the adj JSON contract ork accepts (adj 97,
// boundary.contract-pin, decided ork-sets-checks).
var acceptedAdjContracts = []int{1}

// AcceptedAdjContracts returns the adj contract versions ork supports.
func AcceptedAdjContracts() []int { return slices.Clone(acceptedAdjContracts) }

// AdjContractAccepted reports whether v is in the accepted adj set.
func AdjContractAccepted(v int) bool { return slices.Contains(acceptedAdjContracts, v) }

// AcceptedAdjContractsPhrase returns the adj contract ork accepts.
func AcceptedAdjContractsPhrase() string { return "adj-json v1" }

// CheckAdjContract refuses a pin that is not the version adj speaks, a pin
// outside the accepted set, or a spoken version outside it (adj 97). An
// unpinned repo is checked against the accepted set alone. The error names
// the versions.
func CheckAdjContract(contract string, version int, pinned *int) error {
	spoken := contract
	if spoken == "" {
		spoken = fmt.Sprintf("adj-json v%d", version)
	}
	if pinned != nil && *pinned != version {
		return fmt.Errorf("this project pins adj-json v%d, but this adj speaks %s", *pinned, spoken)
	}
	if pinned != nil && !AdjContractAccepted(*pinned) {
		return fmt.Errorf("adj pin v%d is outside what ork accepts (%s)", *pinned, AcceptedAdjContractsPhrase())
	}
	if !AdjContractAccepted(version) {
		return fmt.Errorf("this adj speaks %s, which ork does not accept (%s)", spoken, AcceptedAdjContractsPhrase())
	}
	return nil
}

// ContractsPhrase formats relay versions as a readable list: v12, v11 or v12,
// v10, v11 or v12 (adj 709, cli.accepted-list-hook).
func ContractsPhrase(versions []int) string {
	parts := make([]string, len(versions))
	for i, v := range versions {
		parts[i] = "v" + strconv.Itoa(v)
	}
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}

// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// S1041 (adj 919, launch.reviewer-git-check-ignore): the claude reviewer and
// gate list admits read-only git check-ignore, plain and pinned to the
// worktree, and keeps every read-only entry.
func TestReviewerGateReadOnlyAllowlistAdmitsCheckIgnore(t *testing.T) {
	list := ReviewerGateReadOnlyAllowlist("/w")
	allowed := []string{
		"git check-ignore -- .scratch/relay-snapshot.py",
		"git -C /w check-ignore -v -- a.go",
	}
	for _, command := range allowed {
		if got := matchingEntries(list, command); len(got) == 0 {
			t.Errorf("%q matches no entry of the reviewer and gate list", command)
		}
	}
	if got := matchingEntries(list, "git -C /other check-ignore a.go"); len(got) != 0 {
		t.Errorf("git -C /other check-ignore a.go matches %v, want none", got)
	}
	for _, entry := range LocalReadOnlyAllowlist("/w") {
		if !slices.Contains(list, entry) {
			t.Errorf("reviewer and gate list lacks read-only entry %s", entry)
		}
	}
	for _, entry := range list {
		if strings.HasPrefix(entry, "Bash(git -C *") {
			t.Errorf("entry %s is not pinned to the worktree", entry)
		}
	}
	for _, command := range allowed {
		if got := matchingEntries(LocalReadOnlyAllowlist("/w"), command); len(got) != 0 {
			t.Errorf("read-only list matches %q with %v, want none", command, got)
		}
	}
}

// S1098 (adj 917, roles.reviewer-gate-python-unittest): the claude reviewer
// and gate list admits python3 -m unittest and no other python3 command; the
// read-only list admits none of them.
func TestReviewerGateReadOnlyAllowlistAdmitsPythonUnittest(t *testing.T) {
	list := ReviewerGateReadOnlyAllowlist("/w")
	allowed := []string{
		"python3 -m unittest discover -s tests -t tests -k '*UnspecifiedWarning*'",
		"python3 -m unittest tests.test_cli",
	}
	denied := []string{
		"python3 tests/affected.py --run",
		"python3 -c 'print(1)'",
	}
	for _, command := range allowed {
		if got := matchingEntries(list, command); len(got) == 0 {
			t.Errorf("%q matches no entry of the reviewer and gate list", command)
		}
	}
	for _, command := range denied {
		if got := matchingEntries(list, command); len(got) != 0 {
			t.Errorf("reviewer and gate list matches %q with %v, want none", command, got)
		}
	}
	for _, command := range append(allowed, denied...) {
		if got := matchingEntries(LocalReadOnlyAllowlist("/w"), command); len(got) != 0 {
			t.Errorf("read-only list matches %q with %v, want none", command, got)
		}
	}
}

// S1041: the S996 brief marker judges a claude reviewer or gate on the list
// the runner sends, so a git check-ignore Check line is not marked as denied.
func TestReviewerGateBriefDoesNotMarkCheckIgnoreDenied(t *testing.T) {
	in := baseBrief()
	check := "- `git check-ignore -- .scratch/a.py`\n- `git -C " + in.Worktree + " check-ignore -v -- a.go`"
	raw, _ := json.Marshal(map[string]any{"id": "S04", "slice": map[string]any{"sections": []map[string]string{{"heading": "Check", "body": check}}}})
	for _, role := range []string{RoleReviewer, RoleGate} {
		t.Run(role, func(t *testing.T) {
			in := baseBrief()
			in.Role, in.Vendor, in.ReadOnly = role, "claude", true
			in.Allow = []string{"Bash(git check-ignore*)", "Bash(git -C " + in.Worktree + " check-ignore*)"}
			in.SliceJSON = string(raw)
			got, err := BuildBrief(in)
			if err != nil {
				t.Fatal(err)
			}
			_, runnable, found := strings.Cut(got, "## Implementer-runnable Check commands\n\n")
			runnable, _, _ = strings.Cut(runnable, "\n## ")
			if !found {
				t.Fatalf("no runnable group in the brief:\n%s", got)
			}
			for _, line := range []string{"- git check-ignore -- .scratch/a.py\n", "- git -C " + in.Worktree + " check-ignore -v -- a.go\n"} {
				if !strings.Contains(runnable, line) {
					t.Errorf("runnable group lacks %q without a suffix: %q", line, runnable)
				}
			}
			if strings.Contains(runnable, "denied in your read-only sandbox") {
				t.Errorf("check-ignore line is marked as denied: %q", runnable)
			}
		})
	}
}

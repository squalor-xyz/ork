// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestDiffBaseSection(t *testing.T) {
	section := diffBaseSection("abc1234")
	if section == nil {
		t.Fatal("diffBaseSection returned nil for a merge base")
	}
	if section.Title != "Diff base" {
		t.Errorf("title = %q, want Diff base", section.Title)
	}
	for _, want := range []string{"abc1234", "git diff abc1234", "git diff --stat abc1234", "ork api changed", "git diff main", "Do not diff against the base branch by name", "which are not this slice's changes", "git status --short", "untracked"} {
		if !strings.Contains(section.Body, want) {
			t.Errorf("body lacks %q: %s", want, section.Body)
		}
	}
	if got := diffBaseSection(""); got != nil {
		t.Errorf("empty merge base section = %+v, want nil", got)
	}
}

func TestReviewerAndGateBriefsNameTheMergeBase(t *testing.T) {
	h := ucsReviewerHarness(t, ucsReviewerFiles, "internal/x/x.go\x00", nil)
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		_, body, found := strings.Cut(req.Brief, "## Diff base\n\n")
		if req.Role == RoleReviewer || req.Role == RoleGate {
			if !found {
				t.Errorf("%s brief lacks the Diff base section", req.Role)
				continue
			}
			body, _, _ = strings.Cut(body, "\n## ")
			if !strings.Contains(body, "git diff base") {
				t.Errorf("%s Diff base section lacks git diff base: %s", req.Role, body)
			}
		} else if found {
			t.Errorf("%s brief unexpectedly holds the Diff base section", req.Role)
		}
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		if !seen[role] {
			t.Errorf("role %s did not run", role)
		}
	}
}

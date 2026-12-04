// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestOtherRolesOwnerAnswersReachEveryBrief(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) {
		r.Questions = []runrec.Question{
			{Role: RoleImplementer, Round: 1, Text: "Widen the filter?", Answer: "yes: list --all --json --lean too"},
			{Role: RoleGate, Round: 1, Text: "Changelog entry needed?\nThe slice changes tests only.", Answer: "yes"},
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	intro := "The owner answered these questions of other roles in this run. They are settled: check the work against them, and do not ask them again.\n\n"
	implementer := "- implementer, round 1: Widen the filter?\n  Owner answered: yes: list --all --json --lean too\n"
	gate := "- gate, round 1: Changelog entry needed?\n  The slice changes tests only.\n  Owner answered: yes\n"
	seen := map[string]bool{}
	for _, req := range h.runner.requests() {
		seen[req.Role] = true
		t.Run(req.Role, func(t *testing.T) {
			const heading = "\n## Answers the owner gave other roles\n\n"
			if count := strings.Count(req.Brief, heading); count != 1 {
				t.Fatalf("other-role answers section count = %d, want 1", count)
			}
			_, body, _ := strings.Cut(req.Brief, heading)
			body, _, _ = strings.Cut(body, "\n## ")
			want := intro
			if req.Role != RoleImplementer {
				want += implementer
			}
			if req.Role != RoleGate {
				want += gate
			}
			if body != want {
				t.Fatalf("other-role answers body = %q, want %q", body, want)
			}
		})
	}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleGate} {
		if !seen[role] {
			t.Errorf("no brief for %s", role)
		}
	}
}

// TestOtherRolesOwnerAnswersSkipUnanswered guards against listing open questions.
// ork:passes-on-base
func TestOtherRolesOwnerAnswersSkipUnanswered(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) {
		r.Questions = []runrec.Question{{Role: RoleImplementer, Round: 1, Text: "Widen the filter?"}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, req := range h.runner.requests() {
		if strings.Contains(req.Brief, "Answers the owner gave other roles") {
			t.Errorf("%s lists unanswered questions", req.Role)
		}
	}
}

func TestOtherRolesOwnerAnswersMultilineAnswer(t *testing.T) {
	h := newHarness(t)
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.run.Update(func(r *runrec.Record) {
		r.Questions = []runrec.Question{
			{Role: RoleImplementer, Round: 2, Text: "Scope?\n\n", Answer: "yes\nalso the lean output\n\n"},
			{Role: RoleGate, Round: 2, Text: "Entry?", Answer: "yes"},
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, req := range h.runner.requests() {
		if req.Role != RoleReviewer {
			continue
		}
		_, body, found := strings.Cut(req.Brief, "\n## Answers the owner gave other roles\n\n")
		if !found {
			t.Fatal("reviewer lacks other-role answers")
		}
		body, _, _ = strings.Cut(body, "\n## ")
		want := "The owner answered these questions of other roles in this run. They are settled: check the work against them, and do not ask them again.\n\n- implementer, round 2: Scope?\n  Owner answered: yes\n  also the lean output\n- gate, round 2: Entry?\n  Owner answered: yes\n"
		if body != want {
			t.Fatalf("multiline answer body = %q, want %q", body, want)
		}
		return
	}
	t.Fatal("no reviewer brief")
}

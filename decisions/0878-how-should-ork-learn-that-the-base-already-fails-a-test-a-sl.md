---
{
  "id": 878,
  "title": "How should ork learn that the base already fails a test a slice later fixes (S865)?",
  "status": "decided",
  "key": "brief.base-red-tests",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S865 (tool feedback in run ork-20261202-122416-5d5967f3, S834): TestGuideAndDesignCitationsResolve failed on main since merge 414b60f5, and S834 implementer-2 fixed it in internal/docscheck/cite_test.go, outside the slice Files list. ork never runs checks on the base today: the fix brief reads only the branch check log (internal/engine/failures.go), and the base overlays (internal/engine/baseoverlay.go:85) revert one changed file at a time on top of the branch, not the whole base. Speccing S865 needs the source of the base result.",
  "options": [
    {
      "label": "base-rerun",
      "summary": "When a check round fails on tests whose files are outside the slice Files list, ork runs only those tests once in a throwaway checkout of the merge base and names in the reviewer brief each test that fails there and passes on the branch",
      "tradeoffs": "Exact and per run; costs one extra focused go test run in a temp worktree only when such a failure happens; new code path for a detached base checkout"
    },
    {
      "label": "landing-record",
      "summary": "After each landing ork records the names of tests that fail on main in the post-merge checks; a later run's brief names any of them the slice's branch made pass",
      "tradeoffs": "No extra test run; but main can go red outside a landing (hand commits, tracking commits), and a red landing pauses today, so the record is often empty"
    },
    {
      "label": "diff-only",
      "summary": "ork only flags, in the reviewer brief, test files the branch changed outside Files whose tests failed in an earlier check round of this run; it makes no claim about the base",
      "tradeoffs": "Cheapest, no new runs; but it does not answer whether the base was red, which is what the reviewer asked for"
    }
  ],
  "recommendation": {
    "label": "base-rerun",
    "reasoning": "It answers the reviewer's actual question by code, only costs a run when the case arises, and reuses the focused-command builder in failures.go:284."
  },
  "decision": "base-rerun",
  "rationale": "Standing delegation 2026-11-29: take the recommendation on routine owner questions ('just go with your best suggestions ... Don't prompt me except for anything major'); recorded by Claude in the wave session 2026-12-02.",
  "refs": [
    "S865"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1056,
  "title": "When should a finished run's role temp root (~/.local/state/ork/t/<run-key>, with its refs copies) be removed (S1568)?",
  "status": "decided",
  "key": "state.role-tmpdir-retention",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-07",
  "decided_at": "2026-12-08",
  "context": "Adj 491 (roles.socket-tmpdir, state-root) says the TMPDIR root is removed with the run, and docs/state.md says 'removed when retention removes the run'. Store.Prune (internal/runrec/store.go) removes it only for the runs it removes. Adj 1050 now keeps every finished run updated in the last 8 days (keepRunsFor, internal/daemon/landed.go), so about 300 runs keep their temp roots instead of 100. The dashboard reads only the records; disk use was not measured.",
  "options": [
    {
      "label": "landed-early",
      "summary": "each Prune pass also removes the temp root of every finished run its landed predicate accepts (committed and merged or cleaned, not being cleaned), whatever keep and age say; the run directory and record stay until retention removes them"
    },
    {
      "label": "at-cleanup",
      "summary": "remove the temp root when ork cleanup removes the run's worktree and branch (S95); runs never cleaned keep theirs until retention"
    },
    {
      "label": "as-is",
      "summary": "keep adj 491's rule and retire S1568"
    }
  ],
  "recommendation": {
    "label": "landed-early",
    "reasoning": "It reuses Prune's own landed test, needs no new call site, and frees the space as soon as a run can no longer need it; it narrows adj 491's 'removed with the run' to 'removed once the run is landed'."
  },
  "decision": "landed-early",
  "rationale": "Jon, interactive question in session 2026-12-08, chose the recommendation: landed-early.",
  "refs": [
    "S1568",
    "491"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1195,
  "title": "How is the move-only checker run?",
  "status": "decided",
  "key": "move-check.surface",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How is the move-only checker run?\nOptions:\n1. api-command: a read-only `ork api moved` that reviewer and gate briefs name; it diffs like `ork api changed`, prints at most 150 lines and exits 0 whether or not lines differ.\n2. brief-section: ork runs it itself and adds an advisory section to reviewer and gate briefs; this also needs a rule for which slices count as refactors.\n3. both: the command, plus the advisory section.\nRecommend: 1 - a role runs it when a slice is a move, so no new way to mark refactor slices is needed.\nDecision key: move-check.surface",
  "decision": "api-command: a read-only `ork api moved` that reviewer and gate briefs name; it diffs like `ork api changed`, prints at most 150 lines and exits 0 whether or not lines differ.",
  "rationale": "Answered in ork on 2026-12-15: How is the move-only checker run? (S1803)",
  "refs": [
    "S1803"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

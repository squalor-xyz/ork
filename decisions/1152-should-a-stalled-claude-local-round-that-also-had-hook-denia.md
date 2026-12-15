---
{
  "id": 1152,
  "title": "Should a stalled claude-local round that also had hook denials still be retried?",
  "status": "decided",
  "key": "roles.local-stall-retry-denials",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Question: Should a stalled claude-local round that also had hook denials still be retried?\nOptions:\n1. retry: resume it once when its only denials are ork's own approval-hook denials; this adds `internal/engine/round.go` and an engine test to the slice\n2. as written: map the stall in the daemon only; a stalled round with any denial stops the run as it does today, with no retry\nRecommend: 1 - a long local round can easily have a hook deny, adj 1007 says such a deny is not why the round failed, and your default was to retry a stalled round once\nDecision key: roles.local-stall-retry-denials",
  "decision": "retry: resume it once when its only denials are ork's own approval-hook denials; this adds `internal/engine/round.go` and an engine test to the slice",
  "rationale": "Answered in ork on 2026-12-12: Should a stalled claude-local round that also had hook denials still be retried? (S1464)",
  "refs": [
    "S1464"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

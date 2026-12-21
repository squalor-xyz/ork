---
{
  "id": 1370,
  "title": "Should the rewrap-phrase warning refuse run.start?",
  "status": "decided",
  "key": "checks.rewrap-phrase-blocks",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Should the rewrap-phrase warning refuse run.start?\nOptions:\n1. [change] Non-blocking: send the warning to the plan's warnings only, not the refusal list; needs edits to internal/daemon/runs.go and internal/daemon/speccheck.go, outside this slice's Files list.\n2. [keep] As built: the warning joins SliceCheckCommandWarnings, so run.start refuses and the draft check holds the draft, like the other Check-entry warnings.\nRecommend: 1 - the slice's Why says the warning \"blocks nothing\", and a refusal from a heuristic that misreads some flags would stop runs the owner did not intend to stop.\nDecision key: checks.rewrap-phrase-blocks",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-21: Should the rewrap-phrase warning refuse run.start?",
  "refs": [
    "S1312"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

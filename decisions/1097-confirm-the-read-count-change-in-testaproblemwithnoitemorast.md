---
{
  "id": 1097,
  "title": "Confirm the read-count change in TestAProblemWithNoItemOrAStaleRenderStaysRed",
  "status": "decided",
  "key": "engine.branch-reads",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Question: Confirm the read-count change in TestAProblemWithNoItemOrAStaleRenderStaysRed\nOptions:\n1. ACCEPT: keep two branch reads per implementer round and one per reviewer or gate round (test-only change)\n2. CACHE: reuse the round's branch read so each round reads once (product change in states.go); the original count stays\nRecommend: 1 - it matches the owner's answer for the other read count, and the extra read is cheap\nDecision key: engine.branch-reads",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-09: Confirm the read-count change in TestAProblemWithNoItemOrAStaleRenderStaysRed",
  "refs": [
    "S1452"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

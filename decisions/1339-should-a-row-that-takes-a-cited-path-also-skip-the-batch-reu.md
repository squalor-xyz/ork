---
{
  "id": 1339,
  "title": "Should a row that takes a cited path also skip the batch reuse in runSliceChecks?",
  "status": "decided",
  "key": "checks.cited-batch-reuse",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Should a row that takes a cited path also skip the batch reuse in runSliceChecks?\nOptions:\n1. [change] Skip batch reuse when a row takes a cited path: a batch with such a row is run again on each check. Small change in runSliceChecks, plus a test.\n2. [keep] Keep batch reuse: a cited row's earlier result stands while the product and Check text are unchanged, even if the reference tree has changed.\nRecommend: 1 - the reference tree is not in the batch fingerprint, so a stale drift result would silently decide the acceptance criterion.\nDecision key: checks.cited-batch-reuse",
  "decision": "1 - Skip batch reuse when a row takes a cited path (delegate took the recommendation under Jon's standing rule, 2026-12-20).",
  "rationale": "Answered in ork on 2026-12-20: Should a row that takes a cited path also skip the batch reuse in runSliceChecks?",
  "refs": [
    "S1206"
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

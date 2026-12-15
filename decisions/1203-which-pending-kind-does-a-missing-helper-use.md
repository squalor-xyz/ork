---
{
  "id": 1203,
  "title": "Which pending kind does a missing helper use?",
  "status": "decided",
  "key": "engine.vendor-helper-pending-kind",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Which pending kind does a missing helper use?\nOptions:\n1. PendingError: reuse `runrec.PendingError` through `pauseError`. A retry re-runs the preflight, and no record or UI change is needed.\n2. New kind: add a `PendingHelper` kind that the TUI and status show separately. This is more visible but touches `internal/runrec/record.go` and the UI, which brings a UI pass.\nRecommend: 1 - the existing pause already carries a clear reason and a retry path.\nDecision key: engine.vendor-helper-pending-kind",
  "decision": "PendingError: reuse `runrec.PendingError` through `pauseError`. A retry re-runs the preflight, and no record or UI change is needed.",
  "rationale": "Answered in ork on 2026-12-15: Which pending kind does a missing helper use? (S1805)",
  "refs": [
    "S1805"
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

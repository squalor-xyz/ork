---
{
  "id": 735,
  "title": "What does a pass alone do to the round?",
  "status": "decided",
  "key": "checks.flaky-alone-pass",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S701: a failing test outside the diff that passes when rerun alone.",
  "options": [
    {
      "label": "green-flagged",
      "summary": "the check counts green, checks[].flaky and flaky_tests name the tests, the log holds all three runs; no round spent"
    },
    {
      "label": "red-noted",
      "summary": "the round stays red and the fix brief notes the pass alone"
    },
    {
      "label": "pause",
      "summary": "the run pauses for the owner"
    }
  ],
  "recommendation": {
    "label": "green-flagged",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "green-flagged",
  "rationale": "Owner chose 'Green + flagged' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S701"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

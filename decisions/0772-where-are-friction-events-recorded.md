---
{
  "id": 772,
  "title": "Where are friction events recorded?",
  "status": "decided",
  "key": "stats.friction-store",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S727 friction stats.",
  "options": [
    {
      "label": "run-record",
      "summary": "an optional friction event list in each run.json (kind, time, seconds)"
    },
    {
      "label": "existing-fields",
      "summary": "derive from existing fields"
    },
    {
      "label": "own-log",
      "summary": "a separate friction log"
    }
  ],
  "recommendation": {
    "label": "run-record",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "run-record",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S727"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

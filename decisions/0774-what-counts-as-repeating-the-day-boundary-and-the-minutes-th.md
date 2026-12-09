---
{
  "id": 774,
  "title": "What counts as repeating: the day boundary, and the minutes threshold?",
  "status": "decided",
  "key": "stats.friction-threshold",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S727 friction drafts.",
  "options": [
    {
      "label": "utc-20",
      "summary": "two events of one kind on one UTC date, or one event of 20 minutes or more"
    },
    {
      "label": "local-20",
      "summary": "host-local date"
    },
    {
      "label": "rolling-20",
      "summary": "rolling 24 hours"
    }
  ],
  "recommendation": {
    "label": "utc-20",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "utc-20",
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

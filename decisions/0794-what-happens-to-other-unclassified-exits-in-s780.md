---
{
  "id": 794,
  "title": "What happens to other unclassified exits in S780?",
  "status": "decided",
  "key": "vendor.unclassified-exit-cause",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S780 (S719 merged): role exits ending unclassified stop the slice.",
  "options": [
    {
      "label": "name-cause",
      "summary": "the usage-limit exit gets a class, and an unclassified Claude exit's reason carries the first line of its result text"
    },
    {
      "label": "usage-limit-only",
      "summary": "other unclassified exits keep stopping as today"
    },
    {
      "label": "retry-once",
      "summary": "also retry an unclassified exit once before stopping (amends decision 23)"
    }
  ],
  "recommendation": {
    "label": "name-cause",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "name-cause",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S780"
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

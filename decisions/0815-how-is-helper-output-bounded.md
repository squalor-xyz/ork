---
{
  "id": 815,
  "title": "How is helper output bounded?",
  "status": "decided",
  "key": "roles.helper-bound",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Both read caps differ by role.",
  "options": [
    {
      "label": "1",
      "summary": "A fixed 150 lines for every role"
    },
    {
      "label": "2",
      "summary": "The calling role's cap, passed by environment"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S811"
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

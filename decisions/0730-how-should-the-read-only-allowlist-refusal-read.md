---
{
  "id": 730,
  "title": "How should the read-only allowlist refusal read?",
  "status": "decided",
  "key": "ui.read-only-refusal-wording",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "The refusal says 'the registry gives it an allowlist' for an --allow call too.",
  "options": [
    {
      "label": "reword-once",
      "summary": "role ROLE is read-only, so it takes no allowlist"
    },
    {
      "label": "reword-and-drop",
      "summary": "typed engine error drops the repeated role name"
    },
    {
      "label": "two-wordings",
      "summary": "separate projects set and run start wordings"
    }
  ],
  "recommendation": {
    "label": "reword-once",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "reword-once",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S680"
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

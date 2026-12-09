---
{
  "id": 817,
  "title": "How do cloud roles learn the ork api helpers?",
  "status": "decided",
  "key": "roles.helper-prompt",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Cloud roles have no Read cap, so they must be told the helpers exist.",
  "options": [
    {
      "label": "1",
      "summary": "One short section built in code in every role's brief"
    },
    {
      "label": "2",
      "summary": "One line in each of the ten role prompts"
    },
    {
      "label": "3",
      "summary": "Local system prompt only"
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

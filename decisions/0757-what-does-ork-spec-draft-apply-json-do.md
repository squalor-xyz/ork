---
{
  "id": 757,
  "title": "What does ork spec draft --apply --json do?",
  "status": "decided",
  "key": "cli.spec-draft-apply-json",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S729 --apply; --json is defined as applies nothing.",
  "options": [
    {
      "label": "usage-error",
      "summary": "the two flags cannot be combined"
    },
    {
      "label": "apply-and-json",
      "summary": "apply and print JSON"
    }
  ],
  "recommendation": {
    "label": "usage-error",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "usage-error",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S729"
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

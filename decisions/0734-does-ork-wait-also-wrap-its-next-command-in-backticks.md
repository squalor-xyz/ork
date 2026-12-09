---
{
  "id": 734,
  "title": "Does ork wait also wrap its next: command in backticks?",
  "status": "decided",
  "key": "cli.wait-next-hint-quotes",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S689: bare next: commands sit next to backticked hints in ork status and ork show.",
  "options": [
    {
      "label": "status-show-only",
      "summary": "only ork status and ork show; ork wait keeps bare next:"
    },
    {
      "label": "include-wait",
      "summary": "also wrap next: in ork wait"
    }
  ],
  "recommendation": {
    "label": "status-show-only",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "status-show-only",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S689"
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

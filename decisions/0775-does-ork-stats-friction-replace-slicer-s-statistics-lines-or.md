---
{
  "id": 775,
  "title": "Does ork stats --friction replace slicer's statistics lines or add to them?",
  "status": "decided",
  "key": "stats.friction-output",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S727 ork stats --friction.",
  "options": [
    {
      "label": "replace",
      "summary": "prints only the friction report, no slicer call"
    },
    {
      "label": "add",
      "summary": "slicer's lines then the friction report"
    }
  ],
  "recommendation": {
    "label": "replace",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "replace",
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

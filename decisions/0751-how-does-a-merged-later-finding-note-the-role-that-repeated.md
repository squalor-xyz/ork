---
{
  "id": 751,
  "title": "How does a merged later finding note the role that repeated it?",
  "status": "decided",
  "key": "findings.merge-note",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S732: merge repeated later findings within one run.",
  "options": [
    {
      "label": "text-line",
      "summary": "append 'Also reported by the ROLE in round N.' to the kept finding's Text"
    },
    {
      "label": "new-field",
      "summary": "a list field on runrec.Finding carried on the wire"
    }
  ],
  "recommendation": {
    "label": "text-line",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "text-line",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S732"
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

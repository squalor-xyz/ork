---
{
  "id": 755,
  "title": "Does S734 also add a per-attempt read timeout to Client.Call?",
  "status": "decided",
  "key": "cli.call-timeout",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "A tracking commit call once hung past two minutes; cause unconfirmed.",
  "options": [
    {
      "label": "out-of-scope",
      "summary": "retry EOF and refused only; the hang gets its own slice once reproduced"
    },
    {
      "label": "in-scope",
      "summary": "add a per-attempt read timeout"
    }
  ],
  "recommendation": {
    "label": "out-of-scope",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "out-of-scope",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S734"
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

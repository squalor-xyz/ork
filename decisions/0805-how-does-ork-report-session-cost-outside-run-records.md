---
{
  "id": 805,
  "title": "How does ork report session cost outside run records?",
  "status": "superseded",
  "key": "stats.sessions-command",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S386 plans ork stats --usage per role; the outer session, spec check and spec draft are not in run records.",
  "options": [
    {
      "label": "1",
      "summary": "A new ork stats --sessions flag"
    },
    {
      "label": "2",
      "summary": "Fold it into S386's --usage"
    },
    {
      "label": "3",
      "summary": "A stdlib script in the repo"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "superseded_by": 809,
  "refs": [
    "S802"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    },
    {
      "date": "2026-11-30",
      "event": "supersede",
      "note": "by 809"
    }
  ]
}
---

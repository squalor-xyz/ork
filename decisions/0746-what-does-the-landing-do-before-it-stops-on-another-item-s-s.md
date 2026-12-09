---
{
  "id": 746,
  "title": "What does the landing do before it stops on another item's stray tracking file?",
  "status": "decided",
  "key": "landing.stray-tracking-settle",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S717: landings stop on another item's stray render file that is clean on the next read.",
  "options": [
    {
      "label": "wait-reread",
      "summary": "wait briefly, read the dirty state again, pause only if still dirty; commits nothing of another item's (adj 483 stands)"
    },
    {
      "label": "commit-renders",
      "summary": "commit another item's render itself"
    },
    {
      "label": "both",
      "summary": "re-read, then commit stray renders"
    }
  ],
  "recommendation": {
    "label": "wait-reread",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "wait-reread",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S717"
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

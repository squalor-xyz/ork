---
{
  "id": 760,
  "title": "How does S731 stop landing runs from holding a cap slot?",
  "status": "decided",
  "key": "land.slot-cap",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S731: runs in the land step hold a slot for minutes; S705 waited 21 minutes.",
  "options": [
    {
      "label": "land-no-slot",
      "summary": "a run in state land counts toward neither cap; landings stay one per project at a time"
    },
    {
      "label": "land-cap",
      "summary": "a separate land cap setting"
    },
    {
      "label": "skip-rerun",
      "summary": "skip the land re-run when the product is unchanged"
    }
  ],
  "recommendation": {
    "label": "land-no-slot",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "land-no-slot",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S731"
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

---
{
  "id": 804,
  "title": "What should line 2 do when a 12-column title and a whole daemon wait do not both fit?",
  "status": "decided",
  "key": "ui.daemon-wait-line",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "On the golden 80x24 Overview line 2 has 32 columns; the landing wait is 30 columns, so the 12-column title floor cannot keep it whole.",
  "options": [
    {
      "label": "1",
      "summary": "Keep the floor: leave the 12-column floor, and do not require the golden 80-column Overview to show either wait whole"
    },
    {
      "label": "2",
      "summary": "Drop the title: let a daemon wait cut the title below 12 columns so the wait stays whole"
    },
    {
      "label": "3",
      "summary": "Widen line 2: free kind or project columns so a 12-column title and either whole wait both fit"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S792"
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

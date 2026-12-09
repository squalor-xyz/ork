---
{
  "id": 803,
  "title": "Keep a daemon wait readable on line 2 at 80 columns",
  "status": "decided",
  "key": "ui.line2-daemon-wait",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S792 spec check: 80-col golden Overview has 32 columns on line 2, short of the 40/44 a 12-col title needs beside both daemon waits.",
  "options": [
    {
      "label": "wait-whole",
      "summary": "for these two waits only, cut the title below 12 columns so both waits stay whole at 80x24"
    },
    {
      "label": "keep-floor",
      "summary": "keep the 12-column floor and change the fixture to expect the clipped wait"
    },
    {
      "label": "single-project",
      "summary": "point the fixture at one project"
    }
  ],
  "recommendation": {
    "label": "wait-whole",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "wait-whole",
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

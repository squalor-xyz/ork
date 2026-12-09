---
{
  "id": 747,
  "title": "Is the main lock held or released while the landing waits for a stray file to settle?",
  "status": "decided",
  "key": "landing.settle-wait-lock",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S717 settle wait (adj 605 holds ork-main.lock for the whole landing).",
  "options": [
    {
      "label": "release",
      "summary": "free ork-main.lock during the wait, re-take it and re-check"
    },
    {
      "label": "hold",
      "summary": "keep the lock through the wait"
    }
  ],
  "recommendation": {
    "label": "release",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "release",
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

---
{
  "id": 807,
  "title": "Which paused runs does ork wait --until paused wake on?",
  "status": "decided",
  "key": "wait.paused-slot",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "ork wait misses paused-with-wait runs today.",
  "options": [
    {
      "label": "1",
      "summary": "Skip runs with ResumeWaiting or a daemon wait, as adj 613 does for questions"
    },
    {
      "label": "2",
      "summary": "A new state name such as needs-owner"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S807"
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

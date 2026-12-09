---
{
  "id": 754,
  "title": "How long does the CLI wait for the daemon to come back?",
  "status": "decided",
  "key": "cli.daemon-restart-wait",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S734 retry bound.",
  "options": [
    {
      "label": "start-wait",
      "summary": "reuse StartWait (5 seconds)"
    },
    {
      "label": "new-field",
      "summary": "a separate longer retry bound"
    }
  ],
  "recommendation": {
    "label": "start-wait",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "start-wait",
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

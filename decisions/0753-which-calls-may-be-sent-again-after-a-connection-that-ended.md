---
{
  "id": 753,
  "title": "Which calls may be sent again after a connection that ended in EOF?",
  "status": "decided",
  "key": "cli.daemon-restart-retry",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S734: CLI calls fail with EOF while the daemon restarts after a rebuild.",
  "options": [
    {
      "label": "all-calls",
      "summary": "every daemon call is sent again once"
    },
    {
      "label": "reads-only",
      "summary": "only read calls"
    },
    {
      "label": "refused-only",
      "summary": "only refused dials"
    }
  ],
  "recommendation": {
    "label": "all-calls",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "all-calls",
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

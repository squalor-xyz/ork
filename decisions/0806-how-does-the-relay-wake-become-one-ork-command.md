---
{
  "id": 806,
  "title": "How does the relay wake become one ork command?",
  "status": "decided",
  "key": "cli.relay-tick",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "wake.sh and tick.sh replace several calls per wake.",
  "options": [
    {
      "label": "1",
      "summary": "Flags on ork wait that print the short status, deterministic parts as project settings like --push"
    },
    {
      "label": "2",
      "summary": "A new command"
    },
    {
      "label": "3",
      "summary": "Extend ork status --summary"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S803"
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

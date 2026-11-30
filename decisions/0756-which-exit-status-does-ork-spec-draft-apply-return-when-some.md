---
{
  "id": 756,
  "title": "Which exit status does ork spec draft --apply return when some sections have a problem and are not applied?",
  "status": "decided",
  "key": "cli.spec-draft-apply-exit",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S729 --apply.",
  "options": [
    {
      "label": "exit-0",
      "summary": "exit 0 when the apply call succeeds, like the interactive mode"
    },
    {
      "label": "exit-1",
      "summary": "exit 1 when a section has a problem, still apply the others"
    },
    {
      "label": "refuse-all",
      "summary": "exit 1 and apply nothing"
    }
  ],
  "recommendation": {
    "label": "exit-0",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "exit-0",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S729"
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

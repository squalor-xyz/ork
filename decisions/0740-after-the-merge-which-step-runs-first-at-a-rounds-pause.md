---
{
  "id": 740,
  "title": "After the merge, which step runs first at a rounds pause?",
  "status": "decided",
  "key": "retry.merge-main-checks-first",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S695 --merge-main.",
  "options": [
    {
      "label": "checks-first",
      "summary": "re-run the checks; the implementer runs only if still red"
    },
    {
      "label": "implementer-first",
      "summary": "resume the implementer round"
    }
  ],
  "recommendation": {
    "label": "checks-first",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "checks-first",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S695"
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

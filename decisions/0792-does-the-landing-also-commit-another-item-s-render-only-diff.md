---
{
  "id": 792,
  "title": "Does the landing also commit another item's render-only diff itself?",
  "status": "decided",
  "key": "landing.tracking-commit-scope-2",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S776: stale renders of other items stopped landings 2026-11-30; ork tracking commit will render first.",
  "options": [
    {
      "label": "source-fix-only",
      "summary": "ork tracking commit renders first; adj 483 and the S717 wait stay"
    },
    {
      "label": "landing-commits-render",
      "summary": "the dirty check renders and commits another item's render-only diff, narrowing adj 483"
    }
  ],
  "recommendation": {
    "label": "source-fix-only",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "source-fix-only",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S776"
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

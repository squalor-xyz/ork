---
{
  "id": 785,
  "title": "What does a pass alone do when the failing test's package is one the diff touches?",
  "status": "decided",
  "key": "checks.touched-test-rerun",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S746 (with S748, S750, S757 merged): rerun a failing test before a fix round.",
  "options": [
    {
      "label": "test-and-package",
      "summary": "run the failing tests alone, then each failing package alone; both pass means green and flagged as in adj 735"
    },
    {
      "label": "test-alone",
      "summary": "run the failing tests alone only, green flagged"
    },
    {
      "label": "red-with-results",
      "summary": "stay red and put both results in the fix-round brief"
    }
  ],
  "recommendation": {
    "label": "test-and-package",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "test-and-package",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S746"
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

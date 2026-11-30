---
{
  "id": 777,
  "title": "How does a worktree role get an adj record decided on main after its branch?",
  "status": "decided",
  "key": "roles.worktree-adj-records",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Worktree roles read adj from the worktree, so records decided on main after the branch point are missing (S684).",
  "options": [
    {
      "label": "cited-brief",
      "summary": "ork reads each cited adj record from the main checkout and adds a Cited decisions brief section for every worktree role"
    },
    {
      "label": "read-only-root",
      "summary": "role prompts allow adj show --root MAIN as a read-only exception"
    },
    {
      "label": "fix-in-adj",
      "summary": "file the friction against adj and make no ork change"
    }
  ],
  "recommendation": {
    "label": "cited-brief",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "cited-brief",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S684"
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

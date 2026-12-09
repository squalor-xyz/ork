---
{
  "id": 786,
  "title": "Should ork show whether the failing test passes on main?",
  "status": "decided",
  "key": "checks.main-comparison",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S746 (with S748, S750, S757 merged): rerun a failing test before a fix round.",
  "options": [
    {
      "label": "leave-out",
      "summary": "no run on main; the alone and package runs are the rerun"
    },
    {
      "label": "temp-worktree",
      "summary": "run the failing tests once on the base in a temporary worktree"
    }
  ],
  "recommendation": {
    "label": "leave-out",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "leave-out",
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

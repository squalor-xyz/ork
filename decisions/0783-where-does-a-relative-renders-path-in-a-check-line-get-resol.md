---
{
  "id": 783,
  "title": "Where does a relative -renders path in a Check line get resolved against the worktree?",
  "status": "decided",
  "key": "checks.renders-path",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S770/S771/S772: relative -renders paths leave stray files under the package directory.",
  "options": [
    {
      "label": "render-tests",
      "summary": "the CLI and TUI render tests resolve a relative -renders value against the module root"
    },
    {
      "label": "ork-rewrites",
      "summary": "sliceChecks turns it into a worktree-absolute path"
    },
    {
      "label": "specs-write-DIR",
      "summary": "spec drafts give -renders DIR/.scratch/NAME"
    }
  ],
  "recommendation": {
    "label": "render-tests",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "render-tests",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S770"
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

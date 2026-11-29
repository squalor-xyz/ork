---
{
  "id": 717,
  "title": "What should the check for a pane field written by one mode and read as a default by another be?",
  "status": "decided",
  "key": "tui.pane-field-writers",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S515: a pane field one mode overwrites is read as a default by another mode.",
  "options": [
    {
      "label": "writer-allowlist",
      "summary": "Go AST test lists the functions allowed to write each runPane field, like adjGuardAllowlist"
    },
    {
      "label": "mode-annotation",
      "summary": "per-field mode comments and a lint test"
    },
    {
      "label": "close-covered",
      "summary": "keep the existing behaviour test only"
    },
    {
      "label": "reviewer-prompt",
      "summary": "a reviewer role-prompt line, no code"
    }
  ],
  "recommendation": {
    "label": "writer-allowlist",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "writer-allowlist",
  "rationale": "Owner chose 'Writer allowlist' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S515"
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

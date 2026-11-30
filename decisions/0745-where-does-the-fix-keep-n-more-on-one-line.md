---
{
  "id": 745,
  "title": "Where does the fix keep +N more on one line?",
  "status": "decided",
  "key": "ui.wrap-keep-plus-n-more",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S707: the pane splits '+N more' across lines when it wraps a landing-conflict reason.",
  "options": [
    {
      "label": "shared-wrap",
      "summary": "change breakAt in internal/tui/overview.go so every wrapText caller keeps +N more together"
    },
    {
      "label": "pane-only",
      "summary": "a pane-specific wrap"
    },
    {
      "label": "nbsp",
      "summary": "join +N and more with U+00A0 in the engine text"
    }
  ],
  "recommendation": {
    "label": "shared-wrap",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "shared-wrap",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S707"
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

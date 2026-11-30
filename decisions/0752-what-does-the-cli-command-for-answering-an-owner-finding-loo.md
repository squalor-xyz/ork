---
{
  "id": 752,
  "title": "What does the CLI command for answering an owner finding look like?",
  "status": "decided",
  "key": "ui.owner-finding-cli",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S733: owner findings can only be answered in the TUI run pane.",
  "options": [
    {
      "label": "accept-or-text",
      "summary": "ork finding RUN N (accept | TEXT) on the existing run.answer call"
    },
    {
      "label": "text-only",
      "summary": "ork finding RUN N TEXT only"
    },
    {
      "label": "accept-fix-later",
      "summary": "accept, fix TEXT, later"
    }
  ],
  "recommendation": {
    "label": "accept-or-text",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "accept-or-text",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S733"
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

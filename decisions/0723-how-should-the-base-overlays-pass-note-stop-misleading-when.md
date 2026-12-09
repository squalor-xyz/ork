---
{
  "id": 723,
  "title": "How should the Base overlays pass note stop misleading when an importer's test covers the reverted file?",
  "status": "decided",
  "key": "base-overlay.pass-note-importers",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "The pass note says no test covers a file when an importer's test does.",
  "options": [
    {
      "label": "scope-and-name",
      "summary": "say no test in this package covers it, point to importer lines, name build-failing importers"
    },
    {
      "label": "name-only",
      "summary": "append build-failing importers only"
    },
    {
      "label": "run-importers",
      "summary": "run importer tests with the overlay"
    },
    {
      "label": "symbol-diff",
      "summary": "detect new exported symbols"
    }
  ],
  "recommendation": {
    "label": "scope-and-name",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "scope-and-name",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S659"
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

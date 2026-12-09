---
{
  "id": 729,
  "title": "How does ork decide which CLI render fixtures show a slice's changed output?",
  "status": "decided",
  "key": "ui.cli-fixture-lookup",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S678: the brief should name the CLI render fixtures that show a slice's changed lines, or flag that none exist.",
  "options": [
    {
      "label": "declared-table",
      "summary": "a fixture-to-source-files table in internal/engine, kept in step by a test"
    },
    {
      "label": "run-and-match",
      "summary": "run TestRenderCLIViews and match diff literals"
    },
    {
      "label": "brief-text",
      "summary": "the brief tells the UI pass to pick fixtures"
    }
  ],
  "recommendation": {
    "label": "declared-table",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "declared-table",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S678"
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

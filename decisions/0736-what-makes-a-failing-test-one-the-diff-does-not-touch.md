---
{
  "id": 736,
  "title": "What makes a failing test one the diff does not touch?",
  "status": "decided",
  "key": "checks.untouched-test-criterion",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S701: only tests the diff does not touch may be rerun alone.",
  "options": [
    {
      "label": "package-and-imports",
      "summary": "no changed path in the failing package or any package it imports (go list -test -deps), and go.mod, go.sum, go.work unchanged"
    },
    {
      "label": "package-only",
      "summary": "no changed path in the failing package directory"
    },
    {
      "label": "none",
      "summary": "rerun every failing test alone"
    }
  ],
  "recommendation": {
    "label": "package-and-imports",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "package-and-imports",
  "rationale": "Owner chose 'Package + imports' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S701"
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

---
{
  "id": 1123,
  "title": "Release: run macOS tests with -race?",
  "status": "decided",
  "key": "ci.macos-race",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "options": [
    {
      "label": "race",
      "summary": "keep -race on macOS"
    },
    {
      "label": "no-race",
      "summary": "macOS tests run without -race; Linux keeps it"
    }
  ],
  "recommendation": {
    "label": "race"
  },
  "decision": "no-race",
  "rationale": "Session 2026-12-10: dry run 48581392910 hit the 20m -race timeout on macOS in internal/engine; Jon answered 'Skip -race on macOS'.",
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---

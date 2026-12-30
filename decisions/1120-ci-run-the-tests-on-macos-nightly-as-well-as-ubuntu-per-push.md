---
{
  "id": 1120,
  "title": "CI: run the tests on macOS nightly as well as ubuntu per push",
  "status": "superseded",
  "key": "ci.macos-nightly",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "macOS regressions surfaced only at the v1.4.0 release dry run (48561738705).",
  "options": [
    {
      "label": "nightly",
      "summary": "a scheduled daily macOS job runs go test -race, vet and gofmt"
    },
    {
      "label": "every-push",
      "summary": "macOS on every push"
    },
    {
      "label": "release-only",
      "summary": "keep adj 907"
    }
  ],
  "recommendation": {
    "label": "nightly"
  },
  "decision": "nightly",
  "rationale": "Jon, Claude Code session 2026-12-10, AskUserQuestion: 'Nightly macOS run (Recommended)'",
  "superseded_by": 1492,
  "refs": [
    "S1717"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "supersede",
      "note": "by 1492"
    }
  ]
}
---

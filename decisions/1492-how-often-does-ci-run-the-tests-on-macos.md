---
{
  "id": 1492,
  "title": "How often does CI run the tests on macOS?",
  "status": "decided",
  "key": "ci.macos-weekly",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat, ork orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "decision": "Weekly, on a release tag and on demand; no longer nightly or on each push, in ork, slicer-go, adjudicate and squalify. Commits that change only tracking files run on Linux alone",
  "rationale": "Jon, 2026-12-30, in chat: 'maybe we should remove the macOS CI jobs, or at least run them way less than today?', then 'yes' to moving macOS CI to weekly, pre-release and on-demand runs. All nine failed nightly runs since 2026-12-17 were GitHub having no Mac free",
  "supersedes": [
    1120
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "supersede",
      "note": "supersedes 1120"
    }
  ]
}
---

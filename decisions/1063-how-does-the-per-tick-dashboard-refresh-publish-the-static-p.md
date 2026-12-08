---
{
  "id": 1063,
  "title": "How does the per-tick dashboard refresh publish the static pages?",
  "status": "decided",
  "key": "ui.dashboard-publish-path",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "S1589; Jon asked 2026-12-08 for the refresh to be code.",
  "options": [
    {
      "label": "build-tick-publishes",
      "summary": "Ork builds both pages and writes a publish list; the tick session runs publish_files"
    },
    {
      "label": "ork-publishes",
      "summary": "Ork publishes itself through a claude.ai API"
    },
    {
      "label": "live-serve",
      "summary": "Drop the artifact; serve ork dashboard live on the host"
    }
  ],
  "recommendation": {
    "label": "build-tick-publishes"
  },
  "decision": "build-tick-publishes",
  "rationale": "Jon chose the recommendation, ork builds and the tick publishes, in session 2026-12-08.",
  "refs": [
    "S1589"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

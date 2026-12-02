---
{
  "id": 849,
  "title": "How does the daemon serve the live relay report page?",
  "status": "open",
  "key": "stats.report-live-serve",
  "created": "2026-12-01",
  "options": [
    {
      "label": "sse-localhost",
      "summary": "daemon serves page and data on 127.0.0.1 and pushes changes by server-sent events"
    },
    {
      "label": "poll-localhost",
      "summary": "daemon serves page and data on 127.0.0.1; the page refetches every few seconds"
    },
    {
      "label": "none",
      "summary": "keep S839's static file only"
    }
  ],
  "recommendation": {
    "label": "sse-localhost",
    "reasoning": "Stdlib net/http, no dependency, instant updates from the daemon's run-change events (Store.OnChange); loopback only, so no auth. Reverses nothing in adj 829, which decided S839 only."
  },
  "refs": [
    "S859"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 849,
  "title": "How does the daemon serve the live relay report page?",
  "status": "superseded",
  "key": "stats.report-live-serve",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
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
  "decision": "none",
  "rationale": "Jon, session 43c908, 2026-12-01: 'Let's put it in v1.3. I'm not sure but seems like self refreshing html served up is the best option, right?' then 'Yes let's do that' to folding a self-refreshing page into S839. No live server for now; S859 stays in v1.3.",
  "superseded_by": 924,
  "refs": [
    "S859"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    },
    {
      "date": "2026-12-04",
      "event": "supersede",
      "note": "by 924"
    }
  ]
}
---

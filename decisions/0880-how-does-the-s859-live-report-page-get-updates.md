---
{
  "id": 880,
  "title": "How does the S859 live report page get updates?",
  "status": "decided",
  "key": "stats.report-live-push",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 859 chose a foreground ork stats --serve on 127.0.0.1 with a URL token and Host check. The S859 draft (.scratch/spec/S859-*.md, 2026-12-02) still needs the push method.",
  "options": [
    {
      "label": "sse",
      "summary": "Server-sent events: the server holds one stream per open page and sends a reload event when a run of the project changes (batched over 2 s); stdlib net/http only",
      "tradeoffs": "Updates at once, no client polling; one open connection per tab"
    },
    {
      "label": "poll",
      "summary": "The page polls a token-guarded report.json every few seconds and reloads when it changes",
      "tradeoffs": "Simplest server; up to the poll interval of delay and steady requests"
    }
  ],
  "recommendation": {
    "label": "sse",
    "reasoning": "Stdlib only, immediate, and adj 849 recommended SSE before it decided none for now."
  },
  "decision": "sse",
  "rationale": "Standing delegation 2026-11-29: take the recommendation on routine owner questions ('just go with your best suggestions ... Don't prompt me except for anything major'); recorded by Claude in the wave session 2026-12-02.",
  "refs": [
    "S859"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

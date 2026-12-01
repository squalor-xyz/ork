---
{
  "id": 829,
  "title": "How is the relay report HTML page served?",
  "status": "open",
  "key": "stats.report-page-serving",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "created": "2026-12-01",
  "context": "S839 spec, 2026-12-01. ork has no HTTP server today (no net/http outside internal/ipc; the daemon pushes over its socket, adj 64). Jon asked for a local HTML page in the Squalor look.",
  "options": [
    {
      "label": "static-file",
      "summary": "one self-contained HTML file with the data embedded, no external scripts or fonts, written beside the JSON and opened with file://; stdlib html/template and go:embed"
    },
    {
      "label": "daemon-http",
      "summary": "the daemon serves the page and JSON on a localhost port"
    },
    {
      "label": "json-only",
      "summary": "no page; the artifact is the only view"
    }
  ],
  "recommendation": {
    "label": "static-file",
    "reasoning": "No listener, no port, no new dependency; works offline and with the daemon down."
  },
  "refs": [
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    }
  ]
}
---

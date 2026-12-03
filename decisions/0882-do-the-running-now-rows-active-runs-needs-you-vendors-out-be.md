---
{
  "id": 882,
  "title": "Do the running-now rows (active runs, needs-you, vendors out) belong in S859 or a separate slice?",
  "status": "decided",
  "key": "stats.report-live-rows",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S859 findings list running-now rows that S839 leaves out; the 2026-12-01 Opus review suggested splitting them. The S859 draft leaves them out.",
  "options": [
    {
      "label": "split",
      "summary": "S859 serves S839's page live only; a new slice adds the running-now rows",
      "tradeoffs": "Smaller S859; the rows wait for a second slice"
    },
    {
      "label": "include",
      "summary": "S859 also adds the running-now rows to the served page",
      "tradeoffs": "One slice delivers the whole live page; S859 grows toward size L"
    }
  ],
  "recommendation": {
    "label": "split",
    "reasoning": "Keeps S859 at size M and matches the Opus review."
  },
  "decision": "split",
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

---
{
  "id": 830,
  "title": "When does ork write the relay report automatically?",
  "status": "decided",
  "key": "stats.report-trigger",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S839 spec, 2026-12-01. Jon: ork writes the progress data file automatically. The daemon sees every run state change in Store.OnChange (internal/daemon/runs.go:269).",
  "options": [
    {
      "label": "on-run-end",
      "summary": "the daemon rewrites the file (and the page if it exists) when a run lands, stops or fails, one write at a time, and the command writes it on demand"
    },
    {
      "label": "timer",
      "summary": "the daemon rewrites it every N minutes"
    },
    {
      "label": "command-only",
      "summary": "only the command writes it"
    }
  ],
  "recommendation": {
    "label": "on-run-end",
    "reasoning": "Numbers change only when a run ends; no polling cost."
  },
  "decision": "on-run-end",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Accept all (Recommended)' for adj 825-832; chose the recommendation.",
  "refs": [
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

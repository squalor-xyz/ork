---
{
  "id": 1033,
  "title": "What form does the phone dashboard page take?",
  "status": "decided",
  "key": "ui.dashboard-static",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion in the orchestrator session, 2026-12-07 ~07:55 ET",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Jon views the dashboards as artifacts on his phone; --html pages are 449 KB and 252 KB, mostly unused JSON.",
  "options": [
    {
      "label": "static-flag",
      "summary": "New --html --static: no script, no JSON, Go-drawn SVG charts from pre-totalled rows, newest ~15 runs, no reload, generated-at line; est. 25-35 KB"
    },
    {
      "label": "static-default",
      "summary": "Same small page replaces the --html default"
    },
    {
      "label": "trim-json",
      "summary": "Keep the interactive script, embed only rows it reads"
    }
  ],
  "recommendation": {
    "label": "static-flag",
    "reasoning": "Published copies must stay small (phone, and read in full before publishing); live ork dashboard stays interactive."
  },
  "decision": "static-flag",
  "rationale": "Jon chose '--static flag (Recommended)'.",
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

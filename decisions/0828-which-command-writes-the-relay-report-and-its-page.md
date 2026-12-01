---
{
  "id": 828,
  "title": "Which command writes the relay report and its page?",
  "status": "open",
  "key": "stats.report-command",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "created": "2026-12-01",
  "context": "S839 spec, 2026-12-01. ork stats shows slicer's relay stats (adj 313) and has --friction (S727).",
  "options": [
    {
      "label": "stats-flag",
      "summary": "ork stats [PROJECT] --report [--html] [--out DIR] writes the data file (and the page with --html) and prints the paths"
    },
    {
      "label": "report-cmd",
      "summary": "a new ork report [PROJECT] command"
    },
    {
      "label": "dashboard-cmd",
      "summary": "ork dashboard export [PROJECT]"
    }
  ],
  "recommendation": {
    "label": "stats-flag",
    "reasoning": "Follows adj 313 and the --friction flag; no new top-level command."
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

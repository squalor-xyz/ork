---
{
  "id": 827,
  "title": "What shape is the relay report data file?",
  "status": "decided",
  "key": "stats.report-file-shape",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S839 spec, 2026-12-01. The Claude Dashboard artifact (.scratch/DASHBOARD.md) reads .scratch/relay-snapshot.json, a {rows:[{kind,key,...}]} list with kinds summary, run, question, vendor_out, progress, release, effort, rounds, day, hard, model.",
  "options": [
    {
      "label": "rows",
      "summary": "{version, generated_at, project, rows:[{kind, key, ...}]} with the snapshot's row kinds and field names, so the artifact dataset takes the file unchanged"
    },
    {
      "label": "nested",
      "summary": "one object with typed sections (progress, releases, runs, models); the artifact needs a converter"
    }
  ],
  "recommendation": {
    "label": "rows",
    "reasoning": "The artifact page already binds to these rows (data-source, data-field, data-where in .scratch/relay-page2.html); a version field lets the shape change later."
  },
  "decision": "rows",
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

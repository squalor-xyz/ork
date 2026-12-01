---
{
  "id": 831,
  "title": "Where does ork write the relay report files?",
  "status": "open",
  "key": "stats.report-location",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "created": "2026-12-01",
  "context": "S839 spec, 2026-12-01. docs/state.md:28: nothing is written inside a project except what git and slicer write for a slice.",
  "options": [
    {
      "label": "state-dir",
      "summary": "$XDG_STATE_HOME/ork/reports/<project-key>/relay-report.json and relay-report.html; --out DIR for a one-off copy"
    },
    {
      "label": "project-scratch",
      "summary": "<project>/.scratch/ (needs a state.md exception)"
    }
  ],
  "recommendation": {
    "label": "state-dir",
    "reasoning": "Keeps the state.md rule; the outer session uploads the file to the artifact from there."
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

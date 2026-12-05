---
{
  "id": 996,
  "title": "Tool feedback (feature, ork): Offer an allowed form that captures stdout and stderr separately, such as ork api run-spli",
  "status": "open",
  "key": "tool-feedback.ork-b37b7632",
  "created": "2026-12-05",
  "context": "Proposal: Offer an allowed form that captures stdout and stderr separately, such as ork api run-split CMD\nRole: implementer\nRun: ork-20261205-185840-8fcbee27\nProject: slicer-go\nItem: S26\nEvidence: no redirects are allowed and the Bash tool merges the streams, so I could not tell which stream Python's sync --check text goes to",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

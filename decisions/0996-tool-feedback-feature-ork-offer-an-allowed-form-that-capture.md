---
{
  "id": 996,
  "title": "Tool feedback (feature, ork): Offer an allowed form that captures stdout and stderr separately, such as ork api run-spli",
  "status": "decided",
  "key": "tool-feedback.ork-b37b7632",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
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
  "decision": "file",
  "rationale": "Standing delegation (routine tool-feedback ask), session 75648398, 2026-12-05. Filed as S1376.",
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

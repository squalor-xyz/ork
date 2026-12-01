---
{
  "id": 823,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for ork api outline/sym/files output so the UI pass can render th",
  "status": "decided",
  "key": "tool-feedback.ork-db7d7395",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Proposal: add a CLI render fixture for ork api outline/sym/files output so the UI pass can render the api views\nRole: ui\nRun: ork-20261201-112506-d64d71c6\nProject: ork\nItem: S804\nEvidence: brief says \"internal/cli/api.go: none. No fixture prints this file's output\"",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67) and his instruction to file tool feedback; chose the recommendation.",
  "refs": [
    "S804"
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

---
{
  "id": 824,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for ork api spec so the UI pass can render the new view instead o",
  "status": "decided",
  "key": "tool-feedback.ork-1769f652",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Proposal: add a CLI render fixture for ork api spec so the UI pass can render the new view instead of reading only the golden\nRole: ui\nRun: ork-20261201-114126-f8f0c2c4\nProject: ork\nItem: S805\nEvidence: brief says \"internal/cli/api.go: none. No fixture prints this file's output\"",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67); chose the recommendation.",
  "refs": [
    "S805"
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

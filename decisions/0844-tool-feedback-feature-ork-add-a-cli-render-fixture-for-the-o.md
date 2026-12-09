---
{
  "id": 844,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for the ork api subcommands' text output so the UI pass can show ",
  "status": "decided",
  "key": "tool-feedback.ork-052528b8",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Proposal: add a CLI render fixture for the ork api subcommands' text output so the UI pass can show refs and sym lines on the card\nRole: ui\nRun: ork-20261201-183238-cd7d406f\nProject: ork\nItem: S813\nEvidence: brief says \"internal/cli/api.go: none. No fixture prints this file's output\"",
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
  "rationale": "Routine tool-feedback ask; taking the recommendation under Jon's standing instruction (take-recommendations), session 2026-12-02.",
  "refs": [
    "S813"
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

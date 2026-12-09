---
{
  "id": 763,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for ork spec draft (interactive and --apply) so the UI pass can r",
  "status": "decided",
  "key": "tool-feedback.ork-ac5f3234",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Proposal: add a CLI render fixture for ork spec draft (interactive and --apply) so the UI pass can render specdraft.go output instead of tracing it\nRole: ui\nRun: ork-20261130-045521-97a8ca3d\nProject: ork\nItem: S729\nEvidence: brief says \"internal/cli/specdraft.go: none. No fixture prints this file's output\"",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67); chose the recommendation (file).",
  "refs": [
    "S729"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

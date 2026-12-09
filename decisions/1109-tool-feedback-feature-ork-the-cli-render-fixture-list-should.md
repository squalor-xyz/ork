---
{
  "id": 1109,
  "title": "Tool feedback (feature, ork): the CLI render fixture list should get a fixture for each new output state a slice adds (h",
  "status": "open",
  "key": "tool-feedback.ork-da719519",
  "created": "2026-12-09",
  "context": "Proposal: the CLI render fixture list should get a fixture for each new output state a slice adds (here the api spec no-decision-log state), so the UI pass can render it without changing the tree\nRole: ui\nRun: ork-20261209-205726-ade80a5a\nProject: ork\nItem: S1629\nEvidence: the api fixture (render_test.go renderAPI) writes .adjudicate.json, so the new S1629 output has no fixture and could only be checked through test assertions",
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
  "refs": [
    "S1629"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    }
  ]
}
---

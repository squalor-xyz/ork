---
{
  "id": 1151,
  "title": "Tool feedback (feature, ork): when a diff adds an output string that no render fixture prints, show that on the approval",
  "status": "open",
  "key": "tool-feedback.ork-f1355883",
  "created": "2026-12-12",
  "context": "Proposal: when a diff adds an output string that no render fixture prints, show that on the approval card as a missing-fixture warning\nRole: ui\nRun: ork-20261212-045804-a53a4f81\nProject: ork\nItem: S1780\nEvidence: brief section \"CLI render fixtures for the changed output\" says no fixture prints \"spec-ahead: global cap is full; skipped this tick\"",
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
    "S1780"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    }
  ]
}
---

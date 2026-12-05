---
{
  "id": 965,
  "title": "Tool feedback (feature, ork): when an owner decision asks for notes on other items, have ork check that they exist and l",
  "status": "open",
  "key": "tool-feedback.ork-9bc830fd",
  "created": "2026-12-04",
  "context": "Proposal: when an owner decision asks for notes on other items, have ork check that they exist and list the missing ones in the brief\nRole: reviewer\nRun: ork-20261205-012856-b6c0b747\nProject: slicer-go\nItem: S18\nEvidence: the ops.later-slice-features decision needs notes on S28 and S29; neither has one, and the implementer was not allowed to add them",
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
      "date": "2026-12-04",
      "event": "ask"
    }
  ]
}
---

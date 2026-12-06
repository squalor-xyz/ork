---
{
  "id": 1019,
  "title": "Tool feedback (feature, ork): add a projects-show CLI render fixture so UI passes on projects.json fields can show the s",
  "status": "open",
  "key": "tool-feedback.ork-f221fd68",
  "created": "2026-12-06",
  "context": "Proposal: add a projects-show CLI render fixture so UI passes on projects.json fields can show the show block\nRole: ui\nRun: ork-20261206-133034-8c8a20f6\nProject: ork\nItem: S1420\nEvidence: the brief's fixture list for internal/cli/daemoncmds.go has no fixture that runs `ork projects show`; the new ref_bundle rows at daemoncmds.go:482-487 could not be rendered",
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
    "S1420"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    }
  ]
}
---

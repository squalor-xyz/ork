---
{
  "id": 765,
  "title": "Tool feedback (feature, ork): when no CLI fixture covers a changed output line, the brief should say so instead of listi",
  "status": "open",
  "key": "tool-feedback.ork-0d04b375",
  "created": "2026-11-30",
  "context": "Proposal: when no CLI fixture covers a changed output line, the brief should say so instead of listing unrelated fixtures for the changed file\nRole: ui\nRun: ork-20261130-062413-193b0064\nProject: ork\nItem: S742\nEvidence: the brief listed help,projects-set-refusals,wait-stop for internal/cli/cli.go; none of the three renders contains the changed connect error text",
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
    "S742"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    }
  ]
}
---

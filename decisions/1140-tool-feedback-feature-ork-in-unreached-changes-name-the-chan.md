---
{
  "id": 1140,
  "title": "Tool feedback (feature, ork): In Unreached changes, name the changed call argument a test does not reach (here entry.Ven",
  "status": "open",
  "key": "tool-feedback.ork-a141ccd9",
  "created": "2026-12-11",
  "context": "Proposal: In Unreached changes, name the changed call argument a test does not reach (here entry.Vendor), not only the line range of the whole block\nRole: reviewer\nRun: ork-20261211-121324-cba6d6d6\nProject: ork\nItem: S1733\nEvidence: the round.go:874-889 range covered a whole BriefInput literal when only one argument at round.go:888 changed",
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
    "S1733"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    }
  ]
}
---

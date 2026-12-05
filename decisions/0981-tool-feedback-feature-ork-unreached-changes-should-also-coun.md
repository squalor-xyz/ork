---
{
  "id": 981,
  "title": "Tool feedback (feature, ork): Unreached-changes should also count older tests, or say plainly that a slice test reaching",
  "status": "open",
  "key": "tool-feedback.ork-d6946af5",
  "created": "2026-12-05",
  "context": "Proposal: Unreached-changes should also count older tests, or say plainly that a slice test reaching the code through another handler path is not counted\nRole: reviewer\nRun: ork-20261205-132748-ab804ab2\nProject: slicer-go\nItem: S21\nEvidence: ork listed next.go:148-150 as unreached, yet TestNextStart_ClaimsThePick fails at lifecycle_test.go:412 with next.go reverted",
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
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

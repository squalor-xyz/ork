---
{
  "id": 1031,
  "title": "Tool feedback (feature, ork): let a Files note with several backticked symbols resolve every one of them as a passage",
  "status": "open",
  "key": "tool-feedback.ork-1c70169b",
  "created": "2026-12-07",
  "context": "Proposal: let a Files note with several backticked symbols resolve every one of them as a passage\nRole: implementer\nRun: ork-20261207-120208-6b93d6ac\nProject: ork\nItem: S1482\nEvidence: codemap.NamedTarget stops at the first identifier (internal/codemap/codemap.go:176-181)",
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
    "S1482"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    }
  ]
}
---

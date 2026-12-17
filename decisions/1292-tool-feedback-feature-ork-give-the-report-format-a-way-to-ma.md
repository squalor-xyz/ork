---
{
  "id": 1292,
  "title": "Tool feedback (feature, ork): Give the report format a way to mark a slice as waiting on already-open adj records withou",
  "status": "open",
  "key": "tool-feedback.ork-a779a5f3",
  "created": "2026-12-17",
  "context": "Proposal: Give the report format a way to mark a slice as waiting on already-open adj records without repeating their question blocks\nRole: spec-check\nSpec check: S23, S35\nProject: ainal\nItem: \nEvidence: S23 waits on open adj 55 and 56, but the prompt forbids asking an open question and allows only Ready or question blocks.",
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
      "date": "2026-12-17",
      "event": "ask"
    }
  ]
}
---

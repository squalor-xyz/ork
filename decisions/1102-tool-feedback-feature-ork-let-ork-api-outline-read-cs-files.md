---
{
  "id": 1102,
  "title": "Tool feedback (feature, ork): let ork api outline read .cs files, or say in the brief which languages it reads",
  "status": "open",
  "key": "tool-feedback.ork-ab8632f9",
  "created": "2026-12-09",
  "context": "Proposal: let ork api outline read .cs files, or say in the brief which languages it reads\nRole: reviewer\nRun: ork-20261209-041539-364d\nProject: prism\nItem: S65\nEvidence: `ork api outline .../FileTypeCatalog.cs` gave \"outline reads a .go, .js, .py or .md file\", and the brief's Helpers section suggests outline for any long file in a C# project.\n(Refiled 2026-12-09 from local adj 1093, created 2026-12-08, after an ID clash with origin.)",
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
      "date": "2026-12-09",
      "event": "ask"
    }
  ]
}
---

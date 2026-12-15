---
{
  "id": 1102,
  "title": "Tool feedback (feature, ork): let ork api outline read .cs files, or say in the brief which languages it reads",
  "status": "decided",
  "key": "tool-feedback.ork-ab8632f9",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-09",
  "decided_at": "2026-12-12",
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
  "decision": "duplicate of S1649",
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". S1649 already gave ork api outline .cs support or the brief note.",
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

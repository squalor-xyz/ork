---
{
  "id": 1157,
  "title": "Tool feedback (feature, ork): let `ork api outline` and `ork api sym` read C# files (classes, methods, records)",
  "status": "open",
  "key": "tool-feedback.ork-7fce8721",
  "created": "2026-12-12",
  "context": "Proposal: let `ork api outline` and `ork api sym` read C# files (classes, methods, records)\nRole: architect\nRun: ork-20261211-150635-211a4ff4\nProject: prism\nItem: S97\nEvidence: `ork api outline .../ColumnMapRule.cs` returned \"outline reads a .go, .js, .py or .md file\" and `ork api sym DiffractResult` returned \"no definition of DiffractResult\" in a C# project\nRefiled 2026-12-12 from local adj 1112 (asked 2026-12-11) after an ID clash with origin.",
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
      "date": "2026-12-12",
      "event": "ask"
    }
  ]
}
---

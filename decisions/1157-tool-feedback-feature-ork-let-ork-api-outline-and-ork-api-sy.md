---
{
  "id": 1157,
  "title": "Tool feedback (feature, ork): let `ork api outline` and `ork api sym` read C# files (classes, methods, records)",
  "status": "decided",
  "key": "tool-feedback.ork-7fce8721",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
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
  "decision": "file",
  "rationale": "Jon approved filing the tool-feedback asks with a duplicate check on 2026-12-12 (\"Yes\"). Duplicate of S1798; noted there.",
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

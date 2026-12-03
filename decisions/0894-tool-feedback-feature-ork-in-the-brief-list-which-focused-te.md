---
{
  "id": 894,
  "title": "Tool feedback (feature, ork): In the brief, list which focused tests the implementer's mutation table already proved so ",
  "status": "decided",
  "key": "tool-feedback.ork-74dd65d7",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: In the brief, list which focused tests the implementer's mutation table already proved so the reviewer need not re-derive revert evidence when every changed Go file is a test file\nRole: reviewer\nRun: ork-20261203-083649-2ec928cb\nProject: ork\nItem: S385\nEvidence: Base overlays said \"Every changed Go file is a test file, so a base overlay cannot isolate the product change\"",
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
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Yes, both (Recommended)' (file 894, keep 898)",
  "refs": [
    "S385"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 943,
  "title": "Tool feedback (feature, ork): allow a read-only `python3 -I -c` stdlib inspection, or name a stdlib reference path, so s",
  "status": "decided",
  "key": "tool-feedback.ork-25a7f595",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: allow a read-only `python3 -I -c` stdlib inspection, or name a stdlib reference path, so spec-check can verify stdlib claims a spec cites\nRole: spec-check\nSpec check: s524\nProject: slicer\nItem: s524\nEvidence: `python3 -I -c \"import unittest.main as m, unittest.loader as l, inspect, sys; ...\"` was denied: \"This command requires approval\"",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-04. Filed as S1187; widening the allowlist stays an owner call.",
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

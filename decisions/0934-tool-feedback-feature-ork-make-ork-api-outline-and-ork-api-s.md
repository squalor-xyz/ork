---
{
  "id": 934,
  "title": "Tool feedback (feature, ork): Make `ork api outline` and `ork api sym` read Python files so spec checks of Python projec",
  "status": "decided",
  "key": "tool-feedback.ork-0c9c30ba",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: Make `ork api outline` and `ork api sym` read Python files so spec checks of Python projects such as slicer can use them instead of Grep\nRole: spec-check\nSpec check: s528\nProject: slicer\nItem: s528\nEvidence: `ork api outline src/slicer/check.py` exited 2 with \"outline reads a .go or a .md file\"",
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
  "rationale": "Standing delegation (routine tool-feedback ask, take recommendation), session 1783f04d, 2026-12-04. Filed as S1154.",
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

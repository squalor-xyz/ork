---
{
  "id": 936,
  "title": "Tool feedback (feature, ork): let the reviewer run the installed slicer CLI with --root inside its own temp dir, to chec",
  "status": "decided",
  "key": "tool-feedback.ork-f1dda990",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: let the reviewer run the installed slicer CLI with --root inside its own temp dir, to check behaviour against the oracle\nRole: reviewer\nRun: ork-20261204-181103-9e2f3476\nProject: slicer-go\nItem: S07\nEvidence: slicer --root TMPDIR/p init was denied with no approval surface",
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
  "rationale": "Standing delegation (routine tool-feedback ask, take recommendation), session 1783f04d, 2026-12-04. Filed as S1156; widening the reviewer allowlist stays an owner call.",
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

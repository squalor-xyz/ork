---
{
  "id": 950,
  "title": "Tool feedback (feature, ork): For a revert check of a changed signature, Base overlays could offer an overlay that rever",
  "status": "decided",
  "key": "tool-feedback.ork-1d17e5dc",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: For a revert check of a changed signature, Base overlays could offer an overlay that reverts only the function bodies while keeping the new signature, instead of reporting it does not build\nRole: reviewer\nRun: ork-20261204-231636-5ff9e3b2\nProject: ork\nItem: S1102\nEvidence: both \"Base bodies, this slice's API kept\" entries say \"does not build\", so wiring-only reverts had to rest on the implementer's mutation table",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-04. Filed as S1224.",
  "refs": [
    "S1102"
  ],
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

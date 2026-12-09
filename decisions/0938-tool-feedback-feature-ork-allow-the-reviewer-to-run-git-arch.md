---
{
  "id": 938,
  "title": "Tool feedback (feature, ork): allow the reviewer to run git archive with -o into its own temp dir, so it can check end t",
  "status": "decided",
  "key": "tool-feedback.ork-2064e009",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: allow the reviewer to run git archive with -o into its own temp dir, so it can check end to end that slicer show reads an extracted .slicer\nRole: reviewer\nRun: ork-20261204-184420-f478f0ee\nProject: ork\nItem: S1020\nEvidence: git -C WORKTREE archive --format=tar -o TMPDIR/base.tar BASE -- .slicer was denied with \"requires approval\"",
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
  "rationale": "Standing delegation (routine tool-feedback ask, take recommendation), session 1783f04d, 2026-12-04. Filed as S1174; widening the reviewer allowlist stays an owner call.",
  "refs": [
    "S1020"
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

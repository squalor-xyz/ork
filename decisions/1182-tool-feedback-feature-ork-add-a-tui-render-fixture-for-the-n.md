---
{
  "id": 1182,
  "title": "Tool feedback (feature, ork): add a TUI render fixture for the no-spare-row card with a full-length engine ID, so the UI",
  "status": "decided",
  "key": "tool-feedback.ork-5cd67cc9",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Proposal: add a TUI render fixture for the no-spare-row card with a full-length engine ID, so the UI pass can render the width edge case\nRole: ui\nRun: ork-20261214-050842-058a2d5f\nProject: ork\nItem: S1876\nEvidence: approval-card-unrendered uses run ID \"engine\", so the Run-line marker's width at 80 columns with a real 28-character ID cannot be rendered",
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
  "rationale": "Owner answer 2026-12-14 (session, AskUserQuestion): Jon chose 'File as slices' for the open ork tool-feedback asks",
  "refs": [
    "S1876"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

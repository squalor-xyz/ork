---
{
  "id": 1166,
  "title": "Tool feedback (feature, ork): add a render fixture for rendersCard on the card without Unrendered, so a UI pass can comp",
  "status": "decided",
  "key": "tool-feedback.ork-7ee68c40",
  "decided_by": "Jon",
  "created": "2026-12-13",
  "decided_at": "2026-12-14",
  "context": "Proposal: add a render fixture for rendersCard on the card without Unrendered, so a UI pass can compare the card before and after a new card line at the same size\nRole: ui\nRun: ork-20261213-045358-ce0256f8\nProject: ork\nItem: S1831\nEvidence: approval-card uses a different card than approval-card-unrendered (no Renders line, different step body), so the 80x24 loss of the step lines had to be worked out from pane.go:852-893 instead of compared directly",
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
    "S1831"
  ],
  "history": [
    {
      "date": "2026-12-13",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

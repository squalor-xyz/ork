---
{
  "id": 818,
  "title": "Tool feedback (feature, ork): Map internal/cli/feedback.go to a feedback render fixture so the card can show feedback ou",
  "status": "decided",
  "key": "tool-feedback.ork-cb16fe44",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Proposal: Map internal/cli/feedback.go to a feedback render fixture so the card can show feedback output lines\nRole: ui\nRun: ork-20261201-033342-1f1d0253\nProject: ork\nItem: S765\nEvidence: the brief's fixture table lists none for internal/cli/feedback.go and no existing fixture prints \"possibly covered by done\"",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): routine tool feedback, chose the recommendation.",
  "refs": [
    "S765"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

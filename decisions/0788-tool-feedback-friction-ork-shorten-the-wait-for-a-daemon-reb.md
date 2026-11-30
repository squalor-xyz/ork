---
{
  "id": 788,
  "title": "Tool feedback (friction, ork): Shorten the wait for a daemon rebuild, or let held roles run on while it builds",
  "status": "decided",
  "key": "tool-feedback.ork-ccb736cc",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Proposal: Shorten the wait for a daemon rebuild, or let held roles run on while it builds\nRole: ork\nRun: ork-20261130-160640-40b60ed7, ork-20261130-160600-360ab278\nProject: ork\nItem: \nEvidence: rebuild-wait: 2 events costing 0.0 minutes in ork run records; runs ork-20261130-160640-40b60ed7, ork-20261130-160600-360ab278",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 802,
  "title": "Tool feedback (friction, ork): Stop landings from pausing the run on merge conflicts; merge the base branch earlier or r",
  "status": "decided",
  "key": "tool-feedback.ork-488fdb24",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Proposal: Stop landings from pausing the run on merge conflicts; merge the base branch earlier or resolve tracking-file conflicts without the owner\nRole: ork\nRun: ork-20261130-172411-26c9d8c9, ork-20261130-225935-0affb08b\nProject: ork\nItem: \nEvidence: merge-conflict: 2 events costing 2.6 minutes in ork run records; runs ork-20261130-172411-26c9d8c9, ork-20261130-225935-0affb08b",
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
  "decision": "drop",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): duplicate of S716, whose design question is open as adj 789 for Jon; evidence added to S716.",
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

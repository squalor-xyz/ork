---
{
  "id": 970,
  "title": "Tool feedback (feature, ork): let the UI pass render HTML dashboard fixtures as text, without markup, or as a screenshot",
  "status": "decided",
  "key": "tool-feedback.ork-5e0674cf",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: let the UI pass render HTML dashboard fixtures as text, without markup, or as a screenshot, so the role can judge the drawn page and not only its source\nRole: ui\nRun: ork-20261205-090122-db6e561c\nProject: ork\nItem: S1210\nEvidence: the dashboard-html and dashboard-live renders are 61 KB of HTML source each; chart drawing is done by script, and no fixture shows it",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 75648398, 2026-12-05. Filed as S1284.",
  "refs": [
    "S1210"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

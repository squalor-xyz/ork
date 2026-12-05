---
{
  "id": 958,
  "title": "Tool feedback (feature, ork): offer a headless HTML render (text dump of the page after the script runs, with a filter o",
  "status": "decided",
  "key": "tool-feedback.ork-b2f00734",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: offer a headless HTML render (text dump of the page after the script runs, with a filter or sort applied by hash) so the UI pass can see the dashboard's interactive states\nRole: ui\nRun: ork-20261205-005733-ba5a3b72\nProject: ork\nItem: S1208\nEvidence: dashboard.js filter, chart redraw and sort could only be traced from source; no JS engine is allowed in the sandbox",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-05. Filed as S1234.",
  "refs": [
    "S1208"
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

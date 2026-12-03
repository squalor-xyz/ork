---
{
  "id": 913,
  "title": "Tool feedback (feature, ork): add a render fixture flag for the relay report HTML page (live and static) so the UI pass ",
  "status": "decided",
  "key": "tool-feedback.ork-18b76efe",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: add a render fixture flag for the relay report HTML page (live and static) so the UI pass can render the served page without a browser or a new test file\nRole: ui\nRun: ork-20261203-221721-243cd25d\nProject: ork\nItem: S892\nEvidence: S892 UI pass could not produce any render of report.html; no test or flag writes LivePage output to a directory",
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
  "rationale": "Standing delegation (session 1783f04d, 2026-12-03): take the recommendation on routine owner questions. Filed as S1033.",
  "refs": [
    "S892"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

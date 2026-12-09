---
{
  "id": 944,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for the no-daemon dashboard page (LiveError set) so the partial p",
  "status": "decided",
  "key": "tool-feedback.ork-407a682e",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: add a CLI render fixture for the no-daemon dashboard page (LiveError set) so the partial page reaches the approval card\nRole: ui\nRun: ork-20261204-223722-586242ba\nProject: ork\nItem: S1101\nEvidence: renderViews in internal/cli/render_test.go:112-115 has dashboard-html, dashboard-live and dashboard-help only; the partial page appears only as asserted strings in TestDashboardWithoutDaemonIsPartial",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-04. Filed as S1188.",
  "refs": [
    "S1101"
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

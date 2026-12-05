---
{
  "id": 949,
  "title": "Tool feedback (feature, ork): add a dashboard-partial CLI render fixture (LiveError set) so the UI pass can see the part",
  "status": "decided",
  "key": "tool-feedback.ork-4be2a72c",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: add a dashboard-partial CLI render fixture (LiveError set) so the UI pass can see the partial page without reading tests\nRole: ui\nRun: ork-20261204-231636-5ff9e3b2\nProject: ork\nItem: S1102\nEvidence: the fixture list for internal/cli/dashboard.go names only dashboard-html, dashboard-live and dashboard-help; the LiveError vendor and usage cells are visible only through TestDashboardPageVendorSectionsLiveError",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-04. Duplicate of S1188 (adj 944).",
  "refs": [
    "S1102"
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

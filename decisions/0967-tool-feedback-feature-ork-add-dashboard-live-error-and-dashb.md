---
{
  "id": 967,
  "title": "Tool feedback (feature, ork): add dashboard-live-error and dashboard-empty CLI render fixtures so the UI pass can show t",
  "status": "decided",
  "key": "tool-feedback.ork-41c1b4e3",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: add dashboard-live-error and dashboard-empty CLI render fixtures so the UI pass can show the Not known and empty variants on the card\nRole: ui\nRun: ork-20261205-015036-2d5d1827\nProject: ork\nItem: S1209\nEvidence: the -render-fixture list offers only dashboard-html, dashboard-live and dashboard-help; the live-error and empty panel states could only be checked through TestDashboardPageModelPanelLiveError and TestDashboardPageModelPanelEmpty",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-05. Folded into S1188 (adj 944), which now also covers the dashboard-empty fixture.",
  "refs": [
    "S1209"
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

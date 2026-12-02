---
{
  "id": 876,
  "title": "Tool feedback (feature, ork): list base-overlay revert probes for fixtures added in test-only files, e.g. drop the new r",
  "status": "open",
  "key": "tool-feedback.ork-a84c250b",
  "created": "2026-12-02",
  "context": "Proposal: list base-overlay revert probes for fixtures added in test-only files, e.g. drop the new renderViews entry in memory\nRole: reviewer\nRun: ork-20261202-205637-a1cc56f2\nProject: ork\nItem: S832\nEvidence: TestRenderAPIFixture and TestRenderCLIViewsWritesFiles/api had no overlay command because the whole fixture lives in render_test.go",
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
  "refs": [
    "S832"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    }
  ]
}
---

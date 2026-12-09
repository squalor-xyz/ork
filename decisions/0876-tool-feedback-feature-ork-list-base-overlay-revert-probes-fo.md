---
{
  "id": 876,
  "title": "Tool feedback (feature, ork): list base-overlay revert probes for fixtures added in test-only files, e.g. drop the new r",
  "status": "decided",
  "key": "tool-feedback.ork-a84c250b",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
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
  "decision": "file",
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file, as one combined base-overlay slice (recommended option)",
  "refs": [
    "S832"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

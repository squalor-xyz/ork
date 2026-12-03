---
{
  "id": 875,
  "title": "Tool feedback (feature, ork): when a slice adds a helper that its integration test only uses indirectly, add a Base over",
  "status": "decided",
  "key": "tool-feedback.ork-4ef05bcc",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: when a slice adds a helper that its integration test only uses indirectly, add a Base overlay that reverts the product file and stubs the new helper with the old behavior, so the integration test runs on the base without a hand-made probe\nRole: reviewer\nRun: ork-20261202-173530-65c7e7f8\nProject: ork\nItem: S820\nEvidence: overlay-2-product fails to build (undefined: pushErrorText), so TestProjectWakePushErrorHasNoCallText needed a hand-written stub overlay before it could show red",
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
    "S820"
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

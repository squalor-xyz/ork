---
{
  "id": 1013,
  "title": "Tool feedback (feature, ork): add a base overlay that reverts only the current round's change to a file, so the new fix-",
  "status": "decided",
  "key": "tool-feedback.ork-21ff4ce8",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: add a base overlay that reverts only the current round's change to a file, so the new fix-round tests can be shown red without also reverting earlier rounds\nRole: gate\nRun: ork-20261206-044317-7562bd4a\nProject: slicer-go\nItem: S56\nEvidence: overlay-1 reverts all of common.go plus five other files, so TestMutating_StaleRender_HealedFromSubdir goes red for the missing heal, not specifically for the st.RenderDir() fix",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 75648398, 2026-12-05. Filed as S1421.",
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

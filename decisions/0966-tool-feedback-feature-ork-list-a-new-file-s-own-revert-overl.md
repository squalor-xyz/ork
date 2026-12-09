---
{
  "id": 966,
  "title": "Tool feedback (feature, ork): list a new file's own revert overlay first in the Failing-tests lines, so the gate does no",
  "status": "decided",
  "key": "tool-feedback.ork-8e24f0ca",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: list a new file's own revert overlay first in the Failing-tests lines, so the gate does not run a revert that cannot fail\nRole: gate\nRun: ork-20261205-012856-b6c0b747\nProject: slicer-go\nItem: S18\nEvidence: the brief lists TestInit_MatchesPythonInit under overlay-1 (common.go), which passes, while the revert that turns it red is overlay-3 (setup.go)",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-05. Filed as S1258.",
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

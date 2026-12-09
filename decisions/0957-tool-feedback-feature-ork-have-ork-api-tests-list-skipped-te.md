---
{
  "id": 957,
  "title": "Tool feedback (feature, ork): have ork api tests list skipped test names, not only the count",
  "status": "decided",
  "key": "tool-feedback.ork-bd3efdbb",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: have ork api tests list skipped test names, not only the count\nRole: implementer\nRun: ork-20261205-010248-8ee26159\nProject: slicer-go\nItem: S09\nEvidence: ork api tests ./... printed Skipped: 2 and I had to run go test -v on parity to identify them",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-05. Filed as S1233.",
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

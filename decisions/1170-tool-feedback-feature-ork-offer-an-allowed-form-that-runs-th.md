---
{
  "id": 1170,
  "title": "Tool feedback (feature, ork): offer an allowed form that runs the parity harness with SLICER_PY_SRC set, so a reviewer c",
  "status": "decided",
  "key": "tool-feedback.ork-29b836bb",
  "decided_by": "Jon",
  "created": "2026-12-13",
  "decided_at": "2026-12-14",
  "context": "Proposal: offer an allowed form that runs the parity harness with SLICER_PY_SRC set, so a reviewer can verify a change to a parity scenario\nRole: reviewer\nRun: ork-20261213-055433-1087490c\nProject: slicer-go\nItem: S74\nEvidence: S74 changed parity/scenarios/check.json, and TestParity skips without SLICER_PY_SRC; env prefixes are denied",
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
  "rationale": "Owner answer 2026-12-14 (session, AskUserQuestion): Jon chose 'File as slices' for the open ork tool-feedback asks",
  "history": [
    {
      "date": "2026-12-13",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

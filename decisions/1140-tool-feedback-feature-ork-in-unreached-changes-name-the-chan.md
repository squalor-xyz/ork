---
{
  "id": 1140,
  "title": "Tool feedback (feature, ork): In Unreached changes, name the changed call argument a test does not reach (here entry.Ven",
  "status": "decided",
  "key": "tool-feedback.ork-a141ccd9",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-11",
  "decided_at": "2026-12-12",
  "context": "Proposal: In Unreached changes, name the changed call argument a test does not reach (here entry.Vendor), not only the line range of the whole block\nRole: reviewer\nRun: ork-20261211-121324-cba6d6d6\nProject: ork\nItem: S1733\nEvidence: the round.go:874-889 range covered a whole BriefInput literal when only one argument at round.go:888 changed",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1828.",
  "refs": [
    "S1733"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

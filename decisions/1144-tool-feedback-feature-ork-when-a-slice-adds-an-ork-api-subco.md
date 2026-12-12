---
{
  "id": 1144,
  "title": "Tool feedback (feature, ork): when a slice adds an ork api subcommand, the CLI render fixture api should be able to show",
  "status": "decided",
  "key": "tool-feedback.ork-c70a6e83",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-11",
  "decided_at": "2026-12-12",
  "context": "Proposal: when a slice adds an ork api subcommand, the CLI render fixture api should be able to show its output, or the brief should name a fixture to add\nRole: ui\nRun: ork-20261211-192413-8b6ada5c\nProject: ork\nItem: S1187\nEvidence: api.txt has no pyinspect section, so the new strings \"cut: N more lines\", \"api pyinspect: bad NAME\" and \"python3 failed:\" have no render to check against",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1830.",
  "refs": [
    "S1187"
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

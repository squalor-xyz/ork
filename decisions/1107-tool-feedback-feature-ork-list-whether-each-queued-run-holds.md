---
{
  "id": 1107,
  "title": "Tool feedback (feature, ork): list whether each queued run holds a cap slot in ork api sym output for frontierSlotsLocke",
  "status": "decided",
  "key": "tool-feedback.ork-a1af8186",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-09",
  "decided_at": "2026-12-12",
  "context": "Proposal: list whether each queued run holds a cap slot in ork api sym output for frontierSlotsLocked callers, or add an ork api refs mode that shows the guards around a call\nRole: reviewer\nRun: ork-20261209-153658-ab97405d\nProject: ork\nItem: S1617\nEvidence: tracing whether a refill-queued run under a full project cap is re-picked on the next pass took several greps across runs.go (hasRoomLocked, unfinishedOfItemLocked, frontierSlotsLocked)",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1825.",
  "refs": [
    "S1617"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

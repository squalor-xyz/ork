---
{
  "id": 1040,
  "title": "Tool feedback (feature, ork): Escalate on gate failure per the role matrix: a sliver, split part or whole slice that fai",
  "status": "decided",
  "key": "tool-feedback.ork-1ebd0a3a",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Proposal: Escalate on gate failure per the role matrix: a sliver, split part or whole slice that fails its gate twice moves up its ladder, never down (pieces: codex-local -> haiku high -> terra medium -> sonnet high; whole slices: next cloud row -> sonnet high -> opus medium at effort 3). Today the chain advances only on vendor-out or infra exits.\nFiled by: Claude\nSource: outside a run\nProject: ork\nItem: \nEvidence: Jon, role-matrix review 2026-12-07 (this session); matrix applied to ork, slicer, slicer-go as rule u8/u13-u17. Rule u8. Check first whether currentEntry (internal/engine/engine.go) counts a gate FAIL as a failed row.",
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
    "reasoning": "Filed with ork feedback by Claude; code cannot judge its cost."
  },
  "decision": "file",
  "rationale": "Jon asked for this in the role-matrix review, relay session 2026-12-07: answers 2-6 and the AskUserQuestion picks (local-first slivers for S/1, S/2, M/1; 'Copy now, file live link'); codex 2h out from 'add a wait time once out... maybe 2 hours'.",
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1043,
  "title": "Tool feedback (feature, ork): Per-vendor automatic out duration: codex out_of_credits marks codex out for 2 hours instea",
  "status": "decided",
  "key": "tool-feedback.ork-6eece0e6",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Proposal: Per-vendor automatic out duration: codex out_of_credits marks codex out for 2 hours instead of the fixed 60 minutes, so runs stop failing against it; configurable per vendor.\nFiled by: Claude\nSource: outside a run\nProject: ork\nItem: \nEvidence: Jon, role-matrix review 2026-12-07 (this session); matrix applied to ork, slicer, slicer-go as rule u8/u13-u17. Codex sol 14/14 attempts out_of_credits in the last 24 h (dashboard Usage table, 2026-12-07).",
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

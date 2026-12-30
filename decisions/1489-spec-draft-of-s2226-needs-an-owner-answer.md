---
{
  "id": 1489,
  "title": "Spec draft of S2226 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2226-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: What compaction window should a cloud haiku role get to stay under 100,000 prompt tokens?\nRoutine: yes\nOptions:\n1. 80000: leaves about 20,000 tokens of margin for one large tool result, with somewhat more compactions\n2. 90000: fewer compactions, but only about 10,000 tokens of margin\n3. 70000: the widest margin, matching the local fresh-session threshold, with the most compactions\nRecommend: 1 - cloud roles have no Bash output cap, so a single tool result can add many tokens\nDecision key: roles.haiku-compact-window\n\nNotes for the owner, not questions:\n- I did not verify how Claude Code treats CLAUDE_CODE_AUTO_COMPACT_WINDOW: where compaction triggers relative to the value, or whether a value under 100,000 is honoured. The repo does not set or document it, and I read no external documentation. The human check is what proves it. If the value is ignored, the slice needs another mechanism.\n- The slice is marked size S. I estimate M, because it covers two behaviours in four packages.",
  "decision": "roles.haiku-compact-window: 1 - 80000",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2226 needs an owner answer",
  "refs": [
    "S2226"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

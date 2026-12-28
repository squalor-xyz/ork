---
{
  "id": 1445,
  "title": "Spec draft of S1471 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1471-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "The code cannot tell from a backticked command whether the slice adds a call to it, so the spec needs a rule. The sections above state only the behavior. They fit options 1 to 3, and option 1 or 2 also needs its line format or wording written into Implement and the tests. Option 1 may also need the spec-writing prompt text added to Files. Under option 4 the slice is retired and the draft is not used.\n\nQuestion: How should ork tell an added or changed call from a command that Implement only mentions?\nOptions:\n1. Declared calls line: an optional `Added calls:` line in Implement lists the commands that count (or none); without the line, the list works as it does today.\n2. Call wording: count a command only when its sentence says the slice adds, changes or makes a call; no new line format, but other wording hides a real reply shift.\n3. Hand-run wording: skip a command whose sentence tells the implementer to run it, plus changelog commands; everything else still counts, so mentions in prose remain.\n4. Retire: S1254 already fixes the reported evidence and S1460 covers test-only slices, so change nothing more.\nRecommend: 1 - it is deterministic like the Edited symbols line and hides nothing unless the spec writer declares it, though it only helps specs that carry the line.\nDecision key: speccheck.reply-call-rule",
  "decision": "speccheck.reply-call-rule: 1 Declared calls line: an optional Added calls: line in Implement lists the commands that count; without it the list works as today.",
  "rationale": "Routine; delegate took the recommendation. Deterministic, the same pattern as Edited symbols:, and it hides nothing unless the spec writer declares it.",
  "refs": [
    "S1471"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---

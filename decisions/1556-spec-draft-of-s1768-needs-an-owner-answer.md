---
{
  "id": 1556,
  "title": "Spec draft of S1768 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1768-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should ork flag a new usage-text assertion?\nRoutine: yes\nOptions:\n1. Advisory section: list the lines in the reviewer and gate briefs, and let the reviewer decide.\n2. Blocking check: fail the round until the implementer removes the lines.\nRecommend: 1 - the match is a heuristic, and the similar diff checks such as Repeated comment blocks are advisory.\nDecision key: review.usage-assert-form\n\nQuestion: Which added test lines count as an assertion on usage text?\nRoutine: yes\nOptions:\n1. Identifier and phrases: lines reading `usageText` in CLI tests, plus quoted phrases (8 or more characters, with a space) found on an added usage line.\n2. Identifier only: only lines reading `usageText`; this misses assertions on captured help output.\nRecommend: 1 - it also catches a test that checks command output, and a false hit costs little in an advisory list.\nDecision key: review.usage-assert-match",
  "decision": "review.usage-assert-form: 1 - Advisory section\nreview.usage-assert-match: 1 - Identifier and phrases",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1768 needs an owner answer",
  "refs": [
    "S1768"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---

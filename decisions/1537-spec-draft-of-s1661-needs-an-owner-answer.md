---
{
  "id": 1537,
  "title": "Spec draft of S1661 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1661-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: What should S1661 deliver, now that the flagged helper already refuses every existing state?\nRoutine: yes\nOptions:\n1. guard-test: add a test for decided and closed records on `autoAskSpecQuestion`; no product code changes\n2. retire: retire the slice as already fixed, as S1660 was, and leave that case untested\n3. source-check: add a test that scans the daemon source and fails on an adj filing helper that compares the state with `open` only\nRecommend: 1 - it closes the one real gap with a small behaviour test, while a source scan depends on how the code is written\nDecision key: test.adj-filing-guard",
  "decision": "test.adj-filing-guard: 1 - guard-test",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1661 needs an owner answer",
  "refs": [
    "S1661"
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

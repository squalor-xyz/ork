---
{
  "id": 1547,
  "title": "Spec draft of S1723 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1723-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Where does the guard pass for a test-only slice run?\nRoutine: yes\nOptions:\n1. Reviewer and gate brief: ork runs it by code and adds an advisory section, as Base overlays does.\n2. Reviewer brief only: the same section, but a run whose only review is the gate never sees it.\n3. Blocking check: ork runs it with the round checks and a survivor fails the round.\nRecommend: 1 - ork does the work by code where both review roles read it, and an intended removal of a redundant test does not block a run.\nDecision key: review.test-only-guard-pass\n\nQuestion: Which guards does the pass strip?\nRoutine: yes\nOptions:\n1. Exclusive and stripped: guards whose body the deleted tests reached and the remaining package tests do not, each confirmed by a run with it stripped.\n2. Coverage only: list the same guards from the two coverage runs, with no stripped runs.\n3. Every reached guard: strip each guard the deleted tests reached, including those the remaining tests also run, which finds unasserted guards at many more runs.\nRecommend: 1 - it follows the title, the set is small, and a stripped run proves each survivor.\nDecision key: review.test-only-guard-candidates",
  "decision": "review.test-only-guard-pass: 1 - Reviewer and gate brief\nreview.test-only-guard-candidates: 1 - Exclusive and stripped",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1723 needs an owner answer",
  "refs": [
    "S1723"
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

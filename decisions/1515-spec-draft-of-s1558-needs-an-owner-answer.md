---
{
  "id": 1515,
  "title": "Spec draft of S1558 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1558-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should a missing (new) file fail the implementer round?\nRoutine: yes\nOptions:\n1. round-check-line: the round check runs and is also red with one line per missing file, like the missing named tests of S1561, so the fix brief shows all failures at once.\n2. early-return: skip the round check and send the round straight back, like the no-Files-path round of adj 1441.\nRecommend: 1 - one fix round then carries the missing files together with any build and test failures.\nDecision key: checks.missing-new-file",
  "decision": "checks.missing-new-file: 1 - round-check-line",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1558 needs an owner answer",
  "refs": [
    "S1558"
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

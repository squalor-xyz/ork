---
{
  "id": 1516,
  "title": "Spec draft of S1569 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1569-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should the pinned-hash list decide that a test call refers to a function or method of the changed file?\nRoutine: yes\nOptions:\n1. Type check: resolve calls with stdlib go/types, ignoring errors; exact by receiver and package, but calls through interfaces or unresolved values are not listed.\n2. Syntax rules: skip selector calls on testing parameters and imported package names; less code, but a same-named method on another local type still matches.\nRecommend: 1 - it is the only option that matches by receiver as the title asks, and it needs no dependency.\nDecision key: speccheck.pinned-hash-match",
  "decision": "speccheck.pinned-hash-match: 1 - Type check",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1569 needs an owner answer",
  "refs": [
    "S1569"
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

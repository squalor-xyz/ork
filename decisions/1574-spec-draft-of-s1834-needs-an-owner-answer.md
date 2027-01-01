---
{
  "id": 1574,
  "title": "Spec draft of S1834 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1834-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1834 repeats the done slice S1825. Close it with no code change?\nRoutine: yes\n`ork api refs NAME --guards` exists and its three focused tests pass on main. It does not list early returns, and it shows no condition for the non-test callers of `frontierSlotsLocked` or `hasRoomLocked`, so it may not answer the original refill question by itself.\nOptions:\n1. Close as duplicate: retire S1834 as covered by S1825, with no implementer round.\n2. Add early-return guards: widen S1834 so that refs with guards also lists earlier `if` statements that return before the use.\n3. Add slot state: widen S1834 so that `ork api sym` or a related command shows whether each queued run holds a cap slot, which needs its own design.\nRecommend: 1 - the title asks for either alternative, and S1825 delivered one of them.\nDecision key: tool-feedback.refs-guards-duplicate",
  "decision": "tool-feedback.refs-guards-duplicate: 1 - Close as duplicate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1834 needs an owner answer",
  "refs": [
    "S1834"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

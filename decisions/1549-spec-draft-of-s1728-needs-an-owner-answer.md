---
{
  "id": 1549,
  "title": "Spec draft of S1728 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1728-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: S1516 already covers S1728; close it with no code change?\nRoutine: yes\nS1516 landed 2026-12-30 and its Why names S1728. With option 1 there is nothing to build, so closing the slice in slicer without a relay run also does the job. The draft follows option 1.\nOptions:\n1. Covered: change nothing, verify with the existing tests and close S1728 as done by S1516\n2. Failing lines only: also drop the \"The end of the output\" tail from the Landing blocked brief when failing test lines were found; this needs a new spec\nRecommend: 1 - the reported problem was the warning list, which S1516 removes, and the tail can still hold context the excerpt misses\nDecision key: briefs.land-blocked-tail",
  "decision": "briefs.land-blocked-tail: 1 - Covered",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1728 needs an owner answer",
  "refs": [
    "S1728"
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

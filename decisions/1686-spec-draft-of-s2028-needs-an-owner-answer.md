---
{
  "id": 1686,
  "title": "Spec draft of S2028 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2028-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: Which Check command writes drop a path from Reference paths not found?\nRoutine: yes\nOptions:\n1. output-flags: only values of the output flags ork already knows, such as -coverprofile and -o.\n2. flags-and-redirects: those flag values and also the targets of > and >> redirects.\nRecommend: 1 - it reuses the existing flag set and covers the reported case; redirect targets would need new parsing, because ork's command splitter drops them.\nDecision key: spec.bare-ref-check-writes",
  "decision": "spec.bare-ref-check-writes: 1 - output-flags",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2028 needs an owner answer",
  "refs": [
    "S2028"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---

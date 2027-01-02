---
{
  "id": 1687,
  "title": "Spec draft of S2029 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2029-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: How should ork learn that a decided record holds a slice?\nRoutine: yes\nOptions:\n1. report-line: the spec check writes \"Held: adj N - reason\", ork shows the slice as waiting on adj N and trusts the number without looking it up\n2. slicer-flag: ork leaves a slice with a hold flag out of the batch with no role call, and whoever decides the hold must also set and clear the flag\n3. both: the report line, plus leaving flagged slices out of the batch\nRecommend: 1 - the hold already lives in the record's text, so there is no second marker to keep in step, and the existing waits-on display and autopilot skip are reused\nDecision key: spec-check.held-slice",
  "decision": "spec-check.held-slice: 1 - report-line",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2029 needs an owner answer",
  "refs": [
    "S2029"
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

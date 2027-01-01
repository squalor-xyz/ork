---
{
  "id": 1610,
  "title": "Spec draft of S1885 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1885-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "S1892 asks for the same thing (a way to mark example names in Failing tests), so it may be a duplicate of this slice.\n\nQuestion: How should a spec say that a test name in Failing tests is only example data?\nRoutine: yes\nOptions:\n1. Example marker: `(example)` right after the backticked name means the round check does not require it; the spec-draft prompt says so.\n2. Skip indented lines: names on indented case lines are never required, with no marker, but a name quoted in the bullet's own text still fails the round.\n3. Tell the implementer early: the round check stays as it is and the implementer brief lists the names it will require, so the implementer must fix the spec or add a test before the round ends.\nRecommend: 1 - it is explicit, small, and covers a name quoted in the bullet text, which is the reported case.\nDecision key: checks.example-test-names",
  "decision": "checks.example-test-names: 1 - Example marker",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1885 needs an owner answer",
  "refs": [
    "S1885"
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

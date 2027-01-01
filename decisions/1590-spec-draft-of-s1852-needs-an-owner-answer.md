---
{
  "id": 1590,
  "title": "Spec draft of S1852 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1852-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork tell that a dotted name adj does not find, such as json.dumps or big.name, is not an adj key?\nRoutine: yes\nThis covers only names adj does not find, so a recorded key is never dropped.\nOptions:\n1. known-area: list the name only when its first part is the first part of some recorded adj key; costs one `adj list` call, and hides a missing key in a brand new area\n2. drop-unfiled: leave out every name adj does not find; simplest, but a mistyped or unfiled key is no longer shown at all\n3. python-files: also leave out a whole name held in a `.py` file; follows the `.js` rule, but would not catch any of the three reported names, since `internal` has no `.py` file and two are invented inputs\nRecommend: 1 - it drops all three reported names and still shows a mistyped key in an area already in use\nDecision key: spec.cited-unknown-area",
  "decision": "spec.cited-unknown-area: 1 - known-area",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1852 needs an owner answer",
  "refs": [
    "S1852"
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

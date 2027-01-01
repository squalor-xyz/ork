---
{
  "id": 1586,
  "title": "Spec draft of S1848 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1848-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which commits above the merge base should the brief call another slice's?\nRoutine: yes\nork commits a slice as \"ID: title\", but a branch can also hold commits with other subjects.\nOptions:\n1. By subject ID: a non-merge commit whose subject starts with a slice ID other than this slice's is named as another slice's.\n2. Any commit: every non-merge commit whose subject does not start with this slice's ID is named, including hand commits with no ID.\nRecommend: 1 - it matches the reported case and does not tell a reviewer to skip a hand commit that may be this slice's work.\nDecision key: brief.other-slice-commits",
  "decision": "brief.other-slice-commits: 1 - By subject ID",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1848 needs an owner answer",
  "refs": [
    "S1848"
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

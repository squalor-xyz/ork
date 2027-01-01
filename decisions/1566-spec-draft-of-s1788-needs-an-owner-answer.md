---
{
  "id": 1566,
  "title": "Spec draft of S1788 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1788-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: What should ork do with DIR inside a test -z gofmt Check line?\nRoutine: yes\nThe title says \"flag\" the DIR that the S1775 rewrite exposes. Replacing it fixes the line, and flagging it leaves the author to edit the slice. adj 724 keeps a quoted \"DIR\" as written. In this form DIR is an argument of the inner gofmt command, so option 1 reads it as an unquoted word.\nOptions:\n1. Substitute: replace DIR and DIR/ in DIRS with the worktree, so the row and the whole line run correctly.\n2. Flag: keep DIR as written and record the line as not run by ork, with a reason that names DIR.\nRecommend: 1 - it gives DIR the meaning it has in every other unquoted command position, and needs no edit to the slice.\nDecision key: checks.dir-in-gofmt-test-z",
  "decision": "checks.dir-in-gofmt-test-z: 1 - Substitute",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1788 needs an owner answer",
  "refs": [
    "S1788"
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

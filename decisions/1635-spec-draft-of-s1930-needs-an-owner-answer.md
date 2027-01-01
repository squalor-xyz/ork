---
{
  "id": 1635,
  "title": "Spec draft of S1930 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1930-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: What makes the spec check flag a `go test -run` alternation branch?\nRoutine: yes\nOptions:\n1. Dead or plural miss: flag a branch that matches no test, or that leaves out a test differing by a plural s in one word.\n2. Dead or one-letter miss: flag a dead branch, or a left-out test one letter away; it catches more typos but also flags pairs such as Pass and Pause.\n3. Dead only: flag only a branch that matches no test; this does not catch the S1898 case, where the branch matched the Setup tests.\nRecommend: 1 - it catches the S1898 case with little noise, and most other typos leave a branch dead.\nDecision key: check.run-near-miss",
  "decision": "check.run-near-miss: 1 - Dead or plural miss",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1930 needs an owner answer",
  "refs": [
    "S1930"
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

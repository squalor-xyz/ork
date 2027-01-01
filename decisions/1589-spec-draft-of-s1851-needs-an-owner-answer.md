---
{
  "id": 1589,
  "title": "Spec draft of S1851 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1851-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "The env half of the title already works for `NAME=value` lines inside the worktree. The case in the evidence was a whole-package row with no `-run`, which option 1 does not catch. The slicer-go parity test behind it is reported deleted in the context of adj 1588; I did not verify that.\n\nQuestion: Which go test Check rows should turn red when their tests skip?\nRoutine: yes\nOptions:\n1. Named tests only: a -run row is red when a matching test skipped and none passed; rows without -run are judged as now.\n2. Whole-package rows too: add -v to every judged go test row and apply the same rule; this catches a package only when no test in the row passed, and makes logs much longer.\n3. Any skip: add -v to every judged go test row and turn it red on any skip; this catches the evidence case but also reds legitimate platform or missing-tool skips.\nRecommend: 1 - it has few false reds, follows the existing S1481 rule for -run rows, and matches the focused -run commands that specs are asked to write.\nDecision key: checks.skipped-test-rows",
  "decision": "checks.skipped-test-rows: 1 - Named tests only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1851 needs an owner answer",
  "refs": [
    "S1851"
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

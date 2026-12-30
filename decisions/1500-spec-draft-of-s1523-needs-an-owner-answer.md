---
{
  "id": 1500,
  "title": "Spec draft of S1523 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1523-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: Which readers of the (new) mark should ignore a mark that follows a backticked symbol?\nRoutine: yes\nThe title names only the spec-check report. By reading the code, `parseFileBullets` in codemap, `CheckDraftFiles`, `testdataLockNote` and `newFileWords` also accept (new) from anywhere on the line. For codemap, that means an existing file with a marked symbol resolves as \"(new)\" and its line anchor is not checked.\nOptions:\n1. Report only: change `newFilesThatExist` alone, which is the problem the title names.\n2. All readers: apply the same rule in codemap, the draft Files check, the testdata lock note and the cited-path skip, with tests for each.\nRecommend: 1 - it fixes the reported finding with one small change, and the other readers have no reported failure.\nDecision key: specs.new-mark-scope",
  "decision": "specs.new-mark-scope: 1 - Report only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1523 needs an owner answer",
  "refs": [
    "S1523"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

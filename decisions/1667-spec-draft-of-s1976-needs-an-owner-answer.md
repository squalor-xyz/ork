---
{
  "id": 1667,
  "title": "Spec draft of S1976 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1976-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "S1976 is already implemented. I ran both tests named above in the main checkout and both passed. I did not check whether the running daemon's binary includes commit 4d6827b12.\n\nQuestion: Close S1976 as already covered by S2176?\nRoutine: yes\nOptions:\n1. Close: close S1976 with no code change, citing S2176 and adj 1427.\n2. Add assertion: keep S1976 as a test-only slice that adds `adj ask --help` to the reads in `TestSpecRolesGetTheTrackerReads`.\nRecommend: 1 - both exact entries are in the list and the existing tests cover how it is granted.\nDecision key: launch.spec-help-slice-s1976",
  "refs": [
    "S1976"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

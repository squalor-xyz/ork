---
{
  "id": 1621,
  "title": "Spec draft of S1909 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1909-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "S1230 (adj 1348) was decided and committed after your 2026-12-13 note on this slice, and it admits `git show` for implementers. I ran TestImplementerPresetsAllowGitShow in the main checkout and it passes for both presets.\n\nQuestion: S1909 is already covered by S1230; how should it end?\nRoutine: yes\nOptions:\n1. Close as covered: make no code change and close S1909 as done by S1230.\n2. Also name git log: add a sentence to the implementer brief naming git log -p -1 REV, as the 2026-12-13 note said, although git show is now allowed.\nRecommend: 1 - the denied command form is now allowed, so a brief sentence about a workaround adds nothing.\nDecision key: launch.past-commit-form",
  "refs": [
    "S1909"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

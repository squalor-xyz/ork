---
{
  "id": 1550,
  "title": "Spec draft of S1736 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1736-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: What should ork do when the same failing-test text comes back from a fix round?\nThe rerun the slice asks for already exists (S239, S701, S746). ork pauses today only when the whole check log is identical, times included, and the worktree is unchanged. With a changed worktree, adj 718 says the round still starts and is flagged.\nOptions:\n1. pause-unchanged-tree: compare the failing tests' text without times (new `failure_sha256` field) and pause only when the worktree is unchanged; adj 718 stays\n2. also-flag-changed-tree: as 1, and after a tree change the next round's brief also says the same tests failed with the same text, with no extra check run\n3. pause-any-tree: pause whenever the text repeats, even after a tree change; this changes adj 718\n4. already-covered: retire the slice, since S239, S655 and S746 are enough\nRecommend: 1 - it stops the pointless round, while a repeated assertion after a real change usually means the fix failed and deserves another round\nDecision key: checks.repeated-failure",
  "refs": [
    "S1736"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

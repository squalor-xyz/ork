---
{
  "id": 1625,
  "title": "Spec draft of S1913 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1913-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should a reviewer try the branch's new slicer check lints on the repo's own slices?\nThe title asks to let reviewers run the command. ork can already run it for them through the slicer_check_command setting (adj 979). I could not see whether slicer-go has that setting today.\nOptions:\n1. brief-section: ork runs it through the existing setting and shows the output to the reviewer and gate in its own brief section; no allowlist change\n2. allowlist: let a claude or claude-local reviewer and gate run exactly go run ./cmd/slicer check with --root on their own worktree; this widens the allowlist and replaces the drafted sections\n3. setting-only: set the slicer-go setting and retire the slice with no code; the output stays at the end of the check log, where a large log can cut it\nRecommend: 1 - it covers every reviewer vendor without widening what a role may run, and fixes the truncation risk\nDecision key: launch.reviewer-branch-slicer-check",
  "refs": [
    "S1913"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

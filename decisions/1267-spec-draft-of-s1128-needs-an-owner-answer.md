---
{
  "id": 1267,
  "title": "Spec draft of S1128 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1128-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "The sections above describe the no-change outcome, so there is nothing to implement. If you choose option 1, retire S1128 instead of running it. Options 2 and 3 need a new draft.\n\nOption 2 would import and run worktree code. `Bash(ork api *)` goes to all roles (adj 816), so the spec check and spec draft would get it too.\n\nQuestion: Should reviewers get a way to run a Python probe against the worktree's src?\nOptions:\n1. retire: change nothing and retire S1128; reviewers judge such claims from the source or from unittest runs\n2. api-helper: add a narrow `ork api` helper that imports one named function from the worktree's src, calls it with literal string arguments and prints the result\n3. python-c: allow `python3 -c` with PYTHONPATH set to the worktree src for reviewers, which can write any file and reverses the no-interpreters note\nRecommend: 1 - the reported case is in the Python slicer, which no longer gets runs, and S1092 was retired for that reason\nDecision key: launch.reviewer-python-probe",
  "decision": "Option 1, retire: change nothing and retire S1128; reviewers judge such claims from the source or from unittest runs.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16). It widens nothing.",
  "refs": [
    "S1128"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

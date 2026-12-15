---
{
  "id": 1180,
  "title": "Spec draft of S1800 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1800-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "One command was denied: `git -C /home/jon/code/squalor-xyz/ork log --format=%h%x09%ad%x09%s --date=short -E --grep=S1642|S1750|S1800|S1653|S1655`, with \"This Bash command contains multiple operations. The following parts require approval: S1750, S1800, S1653, S1655\". It was not repeated; single-ID queries for S1642 and S1750 gave what the draft needs.\n\nThe sections above fit options 1 and 2. Option 2 also needs `internal/daemon/runner.go` and its tests in Files. Under option 3 the slice is retired and the sections are not needed.\n\nQuestion: How should S1800 close, now that ork's own Check rows already run from the project folder?\nOptions:\n1. Name the folder in the brief: role sessions stay at the worktree root, and the brief tells the role which project folder its Check commands resolve from and how to run them there.\n2. Start sessions in the project folder: role sessions in a subfolder project start in that folder, which also affects permission rules, instruction loading and the `ork api` commands.\n3. Retire the slice: treat S1642, S1685 and S1750 as enough, and reopen only if a monorepo run shows the failure again.\nRecommend: 1 - it closes the gap found in the code with a brief change and leaves session setup and permissions alone.\nDecision key: checks.role-run-folder",
  "decision": "checks.role-run-folder: 1 (name the folder in the brief).",
  "rationale": "Routine spec-draft question; recommendation taken under Jon's standing take-recommendations rule (session 2026-12-14, Jon: 'keep it going through release')",
  "refs": [
    "S1800"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

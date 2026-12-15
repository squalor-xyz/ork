---
{
  "id": 1193,
  "title": "How should S1800 close, now that ork's own Check rows already run from the project folder?",
  "status": "decided",
  "key": "checks.role-run-folder",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How should S1800 close, now that ork's own Check rows already run from the project folder?\nOptions:\n1. Name the folder in the brief: role sessions stay at the worktree root, and the brief tells the role which project folder its Check commands resolve from and how to run them there.\n2. Start sessions in the project folder: role sessions in a subfolder project start in that folder, which also affects permission rules, instruction loading and the `ork api` commands.\n3. Retire the slice: treat S1642, S1685 and S1750 as enough, and reopen only if a monorepo run shows the failure again.\nRecommend: 1 - it closes the gap found in the code with a brief change and leaves session setup and permissions alone.\nDecision key: checks.role-run-folder",
  "decision": "Name the folder in the brief: role sessions stay at the worktree root, and the brief tells the role which project folder its Check commands resolve from and how to run them there.",
  "rationale": "Answered in ork on 2026-12-15: How should S1800 close, now that ork's own Check rows already run from the project folder? (S1800)",
  "refs": [
    "S1800"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

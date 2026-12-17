---
{
  "id": 1306,
  "title": "How should a new worktree get roadmap renders that match its index?",
  "status": "decided",
  "key": "launch.tracking-renders",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: How should a new worktree get roadmap renders that match its index?\nContext: adj 295 limits the launch commit to the item's own files and the index, and adj 556 added moved items' files. Neither covers the roadmap renders. Slicer can render lazily, so main's renders may be stale when the launch starts.\nOptions:\n1. render-and-commit: when the launch commits the index, run `slicer render` on main first and commit both roadmap renders with it\n2. commit-as-is: commit main's two roadmap renders with the index without rendering first\n3. render-worktree: leave the commit as it is and run `slicer render` in the new worktree's project folder at setup\nRecommend: 1 - main's commit is then consistent in itself, as `ork tracking commit` already does (S776); option 3 leaves uncommitted render changes in the new worktree.\nDecision key: launch.tracking-renders",
  "decision": "render-worktree: leave the commit as it is and run `slicer render` in the new worktree's project folder at setup",
  "rationale": "Answered in ork on 2026-12-17: How should a new worktree get roadmap renders that match its index? (S2077)",
  "refs": [
    "S2077"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1030,
  "title": "A cited file adds `--add-dir` on its parent, and cloud read-only roles run no hook (internal/daemon/runner.go:102). How wide may one cited path make a role's grant?",
  "status": "decided",
  "key": "roles.cited-grant-bounds",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: A cited file adds `--add-dir` on its parent, and cloud read-only roles run no hook (internal/daemon/runner.go:102). How wide may one cited path make a role's grant?\nOptions:\n1. bounded: keep the parent `--add-dir`, but `citedPaths` also drops a path, or a cited file's parent, that is the home dir, an ancestor of it, the project root or an ancestor of it; a file directly in home or a bare `../` then grants nothing\n2. dirs-only: grant cited directories only, within the same bounds; a cited file gets no grant, so the slice must cite its directory\n3. as written: keep only the spec's denials; a cited file directly in home adds the whole home dir, dot dirs included, for hook-less roles, and a backticked `../` grants every sibling repo\nRecommend: 1 - it keeps the \"home dir is never granted\" criterion true and still lets roles read cited files; siblings of a cited file stay readable to hook-less roles\nDecision key: roles.cited-grant-bounds",
  "decision": "bounded: keep the parent `--add-dir`, but `citedPaths` also drops a path, or a cited file's parent, that is the home dir, an ancestor of it, the project root or an ancestor of it; a file directly in home or a bare `../` then grants nothing",
  "rationale": "Answered in ork on 2026-12-07: A cited file adds `--add-dir` on its parent, and cloud read-only roles run no hook (internal/daemon/runner.go:102). How wide may one cited path make a role's grant? (S1487)",
  "refs": [
    "S1487"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

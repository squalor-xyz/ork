---
{
  "id": 1243,
  "title": "Spec draft of S1113 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1113-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "The evidence case (a cited `AGENTS.md` at the top of `../slicer`) is fixed by option 1 or 2. They differ only for a cited file deeper in a repository. Option 3 means this spec is not built.\n\nQuestion: How far should a cited file's read grant reach for a hooked Claude role?\nOptions:\n1. parent-dir: the hook's Read, Grep and Glob reach the cited file's directory, the same one `--add-dir` already adds; untracked files there such as `.env` become readable\n2. repo-root: a cited file grants its whole git repository, within the adj 1030 bounds, in both the adapter and the hook; widest, and needs a repository lookup and an extra adapter test\n3. no-change: keep the file-only grant in the hook and close the slice; a slice that needs the tree cites the directory, such as `../slicer`, which already works\nRecommend: 1 - it matches what adj 1030 already accepted for roles with no hook, with the smallest change\nDecision key: roles.cited-file-read-width",
  "decision": "roles.cited-file-read-width = parent-dir: the read hook reaches the cited file's directory, the same one --add-dir already adds",
  "rationale": "Jon chose the recommended option in an interactive question, answered 2026-12-16",
  "refs": [
    "S1113"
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

---
{
  "id": 1311,
  "title": "Spec draft of S1230 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1230-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-17",
  "decided_at": "2026-12-19",
  "context": "Question: S1230: what form should the implementer's git show entry take?\nContext: the slice note says it waits on exact-argument entries (S1781), chosen over globs. PATH varies, and an exact entry has no placeholder for it. Any trailing `*` also admits later flags such as `--output=FILE`. The implementer's existing `git diff*` and `git log*` entries admit that flag too. The draft's Implement and tests fit options 1 and 2; option 3 needs a redraft.\nOptions:\n1. HEAD glob: `Bash(git show HEAD:*)` and `Bash(git -C * show HEAD:*)`, pinned to the worktree.\n2. Read-only parity: `Bash(git show*)` and `Bash(git -C * show*)`, pinned, which also allows any commit or index revision.\n3. Exact per path: build an exact entry at launch for each path in the slice's Files section; other files stay denied.\n4. Close the slice: add no entry, and the implementer keeps using Read, git diff and git log.\nRecommend: 1 - it covers the reported command and adds no write ability beyond what `git diff*` already gives.\nDecision key: launch.implementer-git-show",
  "decision": "HEAD glob: Bash(git show HEAD:*) and Bash(git -C * show HEAD:*), pinned to the worktree.",
  "rationale": "Jon chose 'HEAD glob (Recommended)'.",
  "refs": [
    "S1230"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

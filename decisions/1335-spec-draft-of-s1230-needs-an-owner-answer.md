---
{
  "id": 1335,
  "title": "Spec draft of S1230 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1230-draft-2",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Context: the entries decided in adj 1311 may not work for a cloud Claude implementer. From my general knowledge of Claude Code (not verified here), a rule ending in `:*` is read as \"this prefix, then a space and anything\". `Bash(git show HEAD:*)` would then match `git show HEAD ...` but not `git show HEAD:PATH`, which is the command this slice is meant to allow. ork's own matcher (`internal/agent/claude/pretool.go`, `wildcard`) treats the colon literally, so claude-local and the Go tests would pass either way. The cloud hook leaves this call to the CLI. The sections above use the adj 1311 spelling. Option 1 or 3 would change the two entry strings and their tests.\n\nQuestion: S1230: which spelling should the HEAD entries use, given that the CLI may read a trailing `:*` as a prefix rule?\nOptions:\n1. No colon: use `git show HEAD*` in both forms, which matches under either reading but also admits bare HEAD, HEAD~N and HEAD^.\n2. Keep adj 1311: land the decided spelling and let the human check show whether the cloud CLI accepts it.\n3. Double star: use `git show HEAD:**` in both forms, which may stay HEAD:PATH only but needs the same probe because its CLI behavior is unknown.\nRecommend: 1 - it does not depend on the `:*` rule and stays anchored at HEAD, while `git diff*` and `git log*` already expose other revisions.\nDecision key: launch.implementer-git-show-form",
  "decision": "2 Keep adj 1311",
  "rationale": "Option 1 would change Jon's decided spelling (adj 1311); a reversal needs Jon, so keep it and let the human check probe the CLI.",
  "refs": [
    "S1230"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

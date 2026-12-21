---
{
  "id": 1379,
  "title": "Spec draft of S1380 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1380-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: Which commands may ork api run-split run?\nOptions:\n1. Role allowlist: CMD runs only when the role's own Bash allowlist would admit the same command. This is the narrowest option and adds no new power, but it needs the policy passed into the CLI.\n2. Fixed read-only list: CMD must start with a fixed set such as `slicer`, `adj`, `git` read subcommands and `go` read-only forms. It is simple, but the list needs upkeep and misses cases like `python3 sync --check`.\n3. Any command in the worktree: no filter beyond the worktree path rule. It is the most useful, but it lets a role run anything, because `Bash(ork api *)` is always allowed.\nRecommend: 1 - it gives the split streams without widening what a role may run.\nDecision key: api.run-split-allowed-commands",
  "decision": "1 role allowlist",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.: no widening of what a role may run.",
  "refs": [
    "S1380"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1644,
  "title": "Spec draft of S1945 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1945-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: S1325 already lets the reviewer run the worktree CLI with go run, so what should S1945 still do?\nS1325 requires HOME and both XDG directories set to the role's temp directory, and the command must end in the root flag naming that directory. Codex and grok roles do not get this grant, and the slice does not record which vendor hit the denial. Choosing option 2 or 3 widens an allowlist and needs the sections drafted again. I ran the three S1325 tests on main and all passed.\nOptions:\n1. Retire as covered: no code change, because the denied command is admitted once it carries the S1325 prefix and root.\n2. Add the worktree root: also admit named read-only commands with the root set to the worktree, drafted together with S1913.\n3. Add a bare form: also admit named read-only commands with no env prefix and no root flag, so the CLI uses its default config and state.\nRecommend: 1 - the reported need is met, and the worktree-root case already has its own slice, S1913.\nDecision key: launch.reviewer-go-run",
  "refs": [
    "S1945"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

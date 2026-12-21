---
{
  "id": 1357,
  "title": "Spec draft of S1325 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1325-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-20 session",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Which roles get the go run entry, and in what form?\nOptions:\n1. Reviewer only, env prefix plus --root pin: the entry is `HOME=T XDG_CONFIG_HOME=T XDG_STATE_HOME=T go -C W run ./cmd/* --root T`. The reviewer is the role that reported the friction. Only a command that ends in `--root` and the temp dir matches.\n2. Reviewer and gate, same form: the gate also runs a CLI smoke test, as it already gets the copy and Python grants.\n3. Reviewer only, no --root pin: the entry is the S1417 form with the reviewer's temp dir. It is simpler, but it admits a `--root` anywhere, so a state-writing command can target the worktree or another tree.\nRecommend: 1 - it matches the reported need and the `ReviewerTempSlicerWrites` rule that a write needs `--root` on the temp dir. It adds the least reach.\nDecision key: launch.reviewer-go-run",
  "decision": "2 reviewer and gate, same form (env prefix plus --root pin)",
  "rationale": "Jon chose 'Reviewer and gate' on 2026-12-20.",
  "refs": [
    "S1325"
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

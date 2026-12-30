---
{
  "id": 1494,
  "title": "Spec draft of S1517 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1517-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: Which Bash commands may name /dev/null as an argument?\nOptions:\n1. git-diff-no-index: only a single `git diff --no-index` command (also with `-C DIR`) with no shell operators, on the local and cloud hooks\n2. any-single-command: /dev/null as a whole word in any one command with no shell operators, such as `cat /dev/null` or `cp a.go /dev/null`\n3. any-argument: /dev/null in any position except a redirect target, including pipes and chains; this needs more parsing and a change to the read-only pipe check\nRecommend: 1 - it covers the reported need and loosens the path boundary the least\nDecision key: launch.dev-null-argument",
  "decision": "launch.dev-null-argument: 1 - git-diff-no-index: only a single git diff --no-index command (also with -C DIR), with no shell operators, may name /dev/null, on the local and cloud hooks",
  "rationale": "Jon, 2026-12-30, in chat: 'yes, only the git diff command'. It covers the reported need and loosens the path boundary the least.",
  "refs": [
    "S1517"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

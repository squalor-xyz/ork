---
{
  "id": 1494,
  "title": "Spec draft of S1517 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1517-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-30",
  "context": "Question: Which Bash commands may name /dev/null as an argument?\nOptions:\n1. git-diff-no-index: only a single `git diff --no-index` command (also with `-C DIR`) with no shell operators, on the local and cloud hooks\n2. any-single-command: /dev/null as a whole word in any one command with no shell operators, such as `cat /dev/null` or `cp a.go /dev/null`\n3. any-argument: /dev/null in any position except a redirect target, including pipes and chains; this needs more parsing and a change to the read-only pipe check\nRecommend: 1 - it covers the reported need and loosens the path boundary the least\nDecision key: launch.dev-null-argument",
  "refs": [
    "S1517"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    }
  ]
}
---

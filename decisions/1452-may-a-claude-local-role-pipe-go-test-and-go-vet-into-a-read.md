---
{
  "id": 1452,
  "title": "May a claude-local role pipe go test and go vet into a read-only filter without asking the owner?",
  "status": "decided",
  "key": "launch.local-test-pipe",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, Claude Code session in the ork checkout, 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "S2207 (2026-12-29) paused on go -C WORKTREE test ./internal/daemon 2>&1 | tail -20. adj 993 allows a pipe only when its first stage is a read tool, a read-only git command or ork api.",
  "options": [
    {
      "label": "allow",
      "summary": "allow go test and go vet inside the worktree as the first stage of a pipe into the filters already allowed"
    },
    {
      "label": "deny-hint",
      "summary": "refuse the pipe at once and tell the role to run go test without it"
    },
    {
      "label": "leave",
      "summary": "keep asking the owner"
    }
  ],
  "recommendation": {
    "label": "allow",
    "reasoning": "it ends the pauses and grants no go command the role does not already have; ork reruns the full check itself, so a hidden exit code cannot land red tests"
  },
  "decision": "allow",
  "rationale": "Jon, 2026-12-29: chose 'File the slice (Recommended)'. Widens adj 993 by these first stages only; the rest of adj 993 stands.",
  "refs": [
    "S2209",
    "S1354",
    "adj:993"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

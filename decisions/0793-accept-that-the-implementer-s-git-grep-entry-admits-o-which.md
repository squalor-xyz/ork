---
{
  "id": 793,
  "title": "Accept that the implementer's git grep entry admits -O, which runs a program?",
  "status": "decided",
  "key": "launch.implementer-git-grep",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S779: implementer denied git -C WORKTREE grep (S768, 2026-11-30).",
  "options": [
    {
      "label": "accept",
      "summary": "add the entry and name -O and --no-index in a residual-risk comment"
    },
    {
      "label": "deny-O",
      "summary": "add the entry plus a --disallowedTools deny pattern for -O"
    },
    {
      "label": "do-not-add",
      "summary": "drop the slice; implementers use the Grep tool"
    }
  ],
  "recommendation": {
    "label": "accept",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "accept",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S779"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 862,
  "title": "Should ork api sym accept --root, or should the brief say the api commands read the working directory?",
  "status": "decided",
  "key": "api.root-flag",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S826: a role ran ork api sym NAME --root and got flag not defined.",
  "options": [
    {
      "label": "brief-cwd",
      "summary": "Keep the flags as they are; the Helpers paragraph says the api commands read the current directory (the worktree), take no --root, and --match is for outline only"
    },
    {
      "label": "accept-root",
      "summary": "Add --root DIR to every api subcommand"
    }
  ],
  "recommendation": {
    "label": "brief-cwd",
    "reasoning": "adj 816 kept Bash(ork api *) safe because no admitted flag names a root (internal/engine/perm.go:41-47); a --root flag would let a read-only role read outside its worktree."
  },
  "decision": "brief-cwd",
  "rationale": "Standing delegation 2026-11-29 (\"just go with your best suggestions\"); routine call while speccing S826, 2026-12-02",
  "refs": [
    "S826"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1351,
  "title": "How should an implementer run the worktree's own ork api command?",
  "status": "decided",
  "key": "api.worktree-binary",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Raised again by ork spec draft S1303 on 2026-12-20; same choice as adj 1350.",
  "options": [
    {
      "label": "api-worktree",
      "summary": "New ork api worktree ARGS builds ./cmd/ork into a temp dir and runs ork api ARGS with it, read-only; no allowlist change"
    },
    {
      "label": "allow-go-build",
      "summary": "Add Bash(go build*) to the implementer allowlist"
    },
    {
      "label": "daemon-built",
      "summary": "ork builds the worktree binary at run start and gives its path in the brief"
    }
  ],
  "recommendation": {
    "label": "api-worktree"
  },
  "decision": "api-worktree",
  "rationale": "Routine; delegate took the recommendation (same as adj 1350): no allowlist change.",
  "supersedes": [
    1350
  ],
  "refs": [
    "S1303"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "supersedes 1350"
    }
  ]
}
---

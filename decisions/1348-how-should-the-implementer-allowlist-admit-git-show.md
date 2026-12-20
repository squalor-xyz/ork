---
{
  "id": 1348,
  "title": "How should the implementer allowlist admit git show?",
  "status": "decided",
  "key": "launch.implementer-git-show",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-20 session",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Raised by ork spec draft S1230 on 2026-12-20.",
  "options": [
    {
      "label": "prefix-glob",
      "summary": "Add Bash(git show*) and Bash(git -C * show*) pinned to the worktree, matching the read-only roles"
    },
    {
      "label": "exact",
      "summary": "One ExactBash entry per Files path: git -C W show HEAD:PATH"
    },
    {
      "label": "glob-flag-block",
      "summary": "Prefix glob plus refuse --output and -O via disallowed tools"
    }
  ],
  "recommendation": {
    "label": "prefix-glob"
  },
  "decision": "prefix-glob",
  "rationale": "Jon chose 'Prefix glob (Recommended)' on 2026-12-20.",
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

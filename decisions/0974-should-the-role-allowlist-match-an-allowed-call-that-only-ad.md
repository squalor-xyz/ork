---
{
  "id": 974,
  "title": "Should the role allowlist match an allowed call that only adds a trailing 2>&1 or single-quoted arguments?",
  "status": "decided",
  "key": "roles.allowlist-trailing-redirect",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "all-roles",
      "summary": "yes, for all roles and vendors"
    },
    {
      "label": "local-only",
      "summary": "yes, claude-local roles only"
    },
    {
      "label": "no",
      "summary": "no change"
    }
  ],
  "recommendation": {
    "label": "local-only",
    "reasoning": "Widens the allowlist; local roles hit it most (S1245 loop)."
  },
  "decision": "all-roles",
  "rationale": "Jon chose 'all-roles' for adj 974 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1225"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

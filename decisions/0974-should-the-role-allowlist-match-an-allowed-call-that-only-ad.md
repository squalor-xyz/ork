---
{
  "id": 974,
  "title": "Should the role allowlist match an allowed call that only adds a trailing 2>&1 or single-quoted arguments?",
  "status": "open",
  "key": "roles.allowlist-trailing-redirect",
  "asked_by": "claude",
  "created": "2026-12-05",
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
  "refs": [
    "S1225"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

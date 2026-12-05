---
{
  "id": 988,
  "title": "How should ork api outline, sym and refs learn which run refs directory outside the worktree they may read (S1321, S1111)?",
  "status": "open",
  "key": "roles.api-outline-refs",
  "asked_by": "claude",
  "created": "2026-12-05",
  "options": [
    {
      "label": "env",
      "summary": "ork passes the run refs dir to roles in a new env variable"
    },
    {
      "label": "state-glob",
      "summary": "accept any path under ork state root matching runs/*/refs"
    },
    {
      "label": "root-flag",
      "summary": "new --root DIR flag, limited to refs dirs"
    },
    {
      "label": "none",
      "summary": "leave it; briefs point roles to rg/sed on the copies"
    }
  ],
  "recommendation": {
    "label": "env",
    "reasoning": "Narrowest grant: only the current run's refs dir. Widens what ork reads, so owner call. S1321 likely duplicates S1111."
  },
  "refs": [
    "S1321",
    "S1111"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

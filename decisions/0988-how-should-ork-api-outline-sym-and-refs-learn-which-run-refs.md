---
{
  "id": 988,
  "title": "How should ork api outline, sym and refs learn which run refs directory outside the worktree they may read (S1321, S1111)?",
  "status": "decided",
  "key": "roles.api-outline-refs",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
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
  "decision": "env",
  "rationale": "Jon chose 'env' for adj 988 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1321",
    "S1111"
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

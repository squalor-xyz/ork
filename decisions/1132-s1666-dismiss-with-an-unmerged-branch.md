---
{
  "id": 1132,
  "title": "S1666: dismiss with an unmerged branch?",
  "status": "decided",
  "key": "runs.dismiss-unmerged",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "options": [
    {
      "label": "refuse",
      "summary": "keep the branch unless --force; --force prints the head SHA then deletes"
    },
    {
      "label": "always",
      "summary": "force-delete and print the SHA"
    }
  ],
  "recommendation": {
    "label": "refuse"
  },
  "decision": "refuse",
  "rationale": "Claude Code session 2026-12-10: Jon chose 'Refuse unless --force'.",
  "refs": [
    "S1666"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---

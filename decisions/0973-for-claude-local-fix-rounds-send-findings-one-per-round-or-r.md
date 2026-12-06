---
{
  "id": 973,
  "title": "For claude-local fix rounds, send findings one per round or run fix rounds at medium effort?",
  "status": "rejected",
  "key": "roles.local-fix-findings",
  "asked_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "one-per-round",
      "summary": "one review finding per fix round"
    },
    {
      "label": "medium-effort",
      "summary": "fix rounds at medium effort"
    },
    {
      "label": "both",
      "summary": "both"
    }
  ],
  "recommendation": {
    "label": "one-per-round",
    "reasoning": "Smaller brief per round keeps local context tight (adj 960-962)."
  },
  "rationale": "Duplicate of adj 971 (same S1226/S1251 question); Jon chose 'wait' on adj 971 in the AskUserQuestion batch of 2026-12-06 (Claude Code session afe4be19).",
  "refs": [
    "S1226"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "reject"
    }
  ]
}
---

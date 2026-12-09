---
{
  "id": 975,
  "title": "When git status fails at the start of a claude-local round, pause or continue with an empty status?",
  "status": "decided",
  "key": "roles.local-git-status-fail",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "pause",
      "summary": "keep pausing, add a test pinning it"
    },
    {
      "label": "continue",
      "summary": "continue with an empty status in the handoff"
    }
  ],
  "recommendation": {
    "label": "pause",
    "reasoning": "A failed git diff --stat already ends the round; read-only roles pause on the same failure."
  },
  "decision": "pause",
  "rationale": "Jon chose 'pause' for adj 975 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1275"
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

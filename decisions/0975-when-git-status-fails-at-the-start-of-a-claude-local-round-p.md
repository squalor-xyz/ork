---
{
  "id": 975,
  "title": "When git status fails at the start of a claude-local round, pause or continue with an empty status?",
  "status": "open",
  "key": "roles.local-git-status-fail",
  "asked_by": "claude",
  "created": "2026-12-05",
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
  "refs": [
    "S1275"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

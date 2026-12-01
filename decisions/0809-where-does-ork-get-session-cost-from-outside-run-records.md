---
{
  "id": 809,
  "title": "Where does ork get session cost from outside run records?",
  "status": "decided",
  "key": "stats.session-source",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Claude transcripts hold usage for outer, spec-check and spec-draft sessions.",
  "options": [
    {
      "label": "1",
      "summary": "ork reads transcript usage fields read-only, new line in docs/boundaries.md"
    },
    {
      "label": "2",
      "summary": "A Claude Code hook logs usage to an ork-owned file"
    },
    {
      "label": "3",
      "summary": "Stay outside ork: keep measurement as a repo script"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Agent recommendation; owner chose differently where noted."
  },
  "decision": "3",
  "rationale": "Jon answered in an interactive question, session 8d711f67, 2026-12-01 (Eastern evening): chose 'Stay outside ork'.",
  "supersedes": [
    805
  ],
  "refs": [
    "S802"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    },
    {
      "date": "2026-11-30",
      "event": "supersede",
      "note": "supersedes 805"
    }
  ]
}
---

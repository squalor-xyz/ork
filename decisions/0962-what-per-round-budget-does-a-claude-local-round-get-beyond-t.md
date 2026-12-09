---
{
  "id": 962,
  "title": "What per-round budget does a claude-local round get beyond the token caps?",
  "status": "decided",
  "key": "roles.local-round-budget",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "options": [
    {
      "label": "stream-64kb",
      "summary": "End the session when one message streams more than 64 KB of text"
    },
    {
      "label": "none",
      "summary": "Token caps only"
    }
  ],
  "recommendation": {
    "label": "stream-64kb",
    "reasoning": "S17 round 1 streamed 380 KB of junk for 32 minutes; real reports are 3-5 KB."
  },
  "decision": "stream-64kb",
  "rationale": "Jon chose this in the question prompt, session 1783f04d, 2026-12-05: '64 KB stream cap'.",
  "refs": [
    "S1240"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

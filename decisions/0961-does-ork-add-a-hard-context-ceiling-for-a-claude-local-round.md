---
{
  "id": 961,
  "title": "Does ork add a hard context ceiling for a claude-local round on top of the 70K fresh-session threshold (adj 335)?",
  "status": "decided",
  "key": "roles.local-hard-ceiling",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "options": [
    {
      "label": "90k",
      "summary": "The first local turn at or over 90K tokens ends the round as an error exit, with no restart or resume"
    },
    {
      "label": "none",
      "summary": "Only the adj 335 threshold"
    }
  ],
  "recommendation": {
    "label": "90k",
    "reasoning": "Keep a local round under 100K for sure; adj 335 stays at 70K."
  },
  "decision": "90k",
  "rationale": "Jon chose this in the question prompt, session 1783f04d, 2026-12-05: 'Keep 70K' (leave adj 335; add only the 90K hard ceiling).",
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

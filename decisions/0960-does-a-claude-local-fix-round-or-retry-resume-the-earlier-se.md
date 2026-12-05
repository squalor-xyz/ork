---
{
  "id": 960,
  "title": "Does a claude-local fix round or retry resume the earlier session?",
  "status": "decided",
  "key": "role.resume-local",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Narrows adj 26 (role.resume) for claude-local only; cloud roles keep resume-else-fresh.",
  "options": [
    {
      "label": "fresh",
      "summary": "Never resume a claude-local session; every local round, fix rounds included, starts a fresh session with a short handoff (slice, diff stat, changed files, open findings)"
    },
    {
      "label": "resume-else-fresh",
      "summary": "Follow adj 26 (role.resume) as for cloud roles"
    }
  ],
  "recommendation": {
    "label": "fresh",
    "reasoning": "S09 fix rounds resumed round 1's session at 80-101K tokens and failed; the local model works best under 64K."
  },
  "decision": "fresh",
  "rationale": "Jon, session 1783f04d, 2026-12-05: 'why not also not resume on a fix round and clear the local context instead?', answering the plan to stop resuming local sessions. Narrows adj 26 for claude-local; cloud roles unchanged.",
  "refs": [
    "S1244"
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

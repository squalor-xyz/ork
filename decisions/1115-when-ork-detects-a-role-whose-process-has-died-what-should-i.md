---
{
  "id": 1115,
  "title": "When ork detects a role whose process has died, what should it do?",
  "status": "decided",
  "key": "roles.dead-process",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session, AskUserQuestion",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "S1688 local implementer vanished twice while ork showed it running (S1691).",
  "options": [
    {
      "label": "retry-then-pause",
      "summary": "re-run the round once on the same vendor; pause if it dies again"
    },
    {
      "label": "pause",
      "summary": "pause at once with the reason"
    },
    {
      "label": "next-vendor",
      "summary": "treat it as a vendor out and move to the next vendor row"
    }
  ],
  "recommendation": {
    "label": "retry-then-pause"
  },
  "decision": "retry-then-pause",
  "rationale": "Jon chose 'Retry once, then pause (Recommended)' on 2026-12-10 for S1691.",
  "refs": [
    "S1691"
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

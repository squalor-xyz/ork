---
{
  "id": 1086,
  "title": "S1618: which stopped runs count as an infra error for the one automatic retry?",
  "status": "decided",
  "key": "launch.autopilot-infra-retry",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, ork session 2026-12-08",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "options": [
    {
      "label": "broad",
      "summary": "connection or unclassified last exit, and pauses of kind lost, interrupted or error"
    },
    {
      "label": "connection-only",
      "summary": "only connection errors"
    }
  ],
  "recommendation": {
    "label": "broad"
  },
  "decision": "broad",
  "rationale": "ork session 2026-12-08: Jon chose 'Broad (Recommended)'. Rate-limit and out-of-credits stops retry once after the vendor returns, as the question stated.",
  "refs": [
    "S1618"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

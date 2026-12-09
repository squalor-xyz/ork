---
{
  "id": 1091,
  "title": "When does the owner session work start?",
  "status": "decided",
  "key": "owner-session.timing",
  "tags": [
    "owner-session"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, 2026-12-08",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Autopilot slices S1617, S1618, S1619 move the outer session's routine into the daemon.",
  "options": [
    {
      "label": "after-autopilot",
      "summary": "Depends on S1617-S1619, with a first step that measures the outer-session work that remains"
    },
    {
      "label": "now",
      "summary": "Start now"
    }
  ],
  "recommendation": {
    "label": "after-autopilot",
    "reasoning": "Autopilot may remove most outer-session turns; measure before building."
  },
  "decision": "after-autopilot",
  "rationale": "Jon, Claude Code session in the main checkout, 2026-12-08, chat reply '1a, 2 yes, 3a, 4a' (3a).",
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

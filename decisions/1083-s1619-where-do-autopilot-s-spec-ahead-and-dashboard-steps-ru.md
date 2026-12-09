---
{
  "id": 1083,
  "title": "S1619: where do autopilot's spec-ahead and dashboard steps run?",
  "status": "decided",
  "key": "launch.autopilot-compose",
  "decided_by": "Jon Robbins",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "options": [
    {
      "label": "in-daemon",
      "summary": "move the CLI-composed steps into the daemon"
    },
    {
      "label": "subprocess",
      "summary": "the daemon runs ork commands"
    }
  ],
  "recommendation": {
    "label": "in-daemon"
  },
  "decision": "in-daemon",
  "rationale": "/clear session, 2026-12-08, interactive question: Jon chose 'Inside daemon'",
  "refs": [
    "S1619"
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

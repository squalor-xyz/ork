---
{
  "id": 1069,
  "title": "Where does the autopilot loop live?",
  "status": "decided",
  "key": "launch.autopilot-placement",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Autopilot for ork; supersedes PROJECT.md 'No unattended runs'.",
  "options": [
    {
      "label": "daemon",
      "summary": "In the daemon on a timer, ork auto on|off|status"
    },
    {
      "label": "tick-command",
      "summary": "An ork auto tick command called by cron or a loop"
    }
  ],
  "recommendation": {
    "label": "daemon"
  },
  "decision": "daemon",
  "rationale": "Jon chose: In the daemon, ork auto on/off",
  "refs": [
    "S1594"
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

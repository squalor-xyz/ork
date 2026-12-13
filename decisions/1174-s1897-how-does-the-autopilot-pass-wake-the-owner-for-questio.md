---
{
  "id": 1174,
  "title": "S1897: how does the autopilot pass wake the owner for questions and failures?",
  "status": "decided",
  "key": "autopilot.owner-wake",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "recorded_by": "claude",
  "created": "2026-12-13",
  "decided_at": "2026-12-13",
  "options": [
    {
      "label": "notify",
      "summary": "run the project's notify_command with ORK_EVENT=auto-question or auto-failure, once per new record or new error"
    },
    {
      "label": "bell",
      "summary": "terminal bell only"
    },
    {
      "label": "status",
      "summary": "no push; auto.status only"
    }
  ],
  "recommendation": {
    "label": "notify",
    "reasoning": "reuses the existing notify hook (notify.go), no new interface"
  },
  "decision": "notify",
  "rationale": "Taken under Jon's standing delegation for routine spec questions (2026-11-29), relayed by the coordinator, session 2026-12-13: recommendation taken.",
  "refs": [
    "S1897"
  ],
  "history": [
    {
      "date": "2026-12-13",
      "event": "ask"
    },
    {
      "date": "2026-12-13",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1175,
  "title": "S1898: where is the autopilot spec-ahead buffer N set?",
  "status": "decided",
  "key": "autopilot.spec-ahead-buffer",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "recorded_by": "claude",
  "created": "2026-12-13",
  "decided_at": "2026-12-13",
  "options": [
    {
      "label": "project",
      "summary": "a per-project setting spec_ahead_buffer (ork project set --spec-ahead-buffer N), 0 or unset means 8"
    },
    {
      "label": "global",
      "summary": "one registry-wide field"
    },
    {
      "label": "const",
      "summary": "keep the constant 8"
    }
  ],
  "recommendation": {
    "label": "project",
    "reasoning": "caps are per project; matches ork wave tick --buffer default 8 (adj 1138)"
  },
  "decision": "project",
  "rationale": "Taken under Jon's standing delegation for routine spec questions (2026-11-29), relayed by the coordinator, session 2026-12-13: recommendation taken.",
  "refs": [
    "S1898"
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

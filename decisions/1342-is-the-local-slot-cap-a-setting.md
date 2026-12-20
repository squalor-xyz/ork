---
{
  "id": 1342,
  "title": "Is the local slot cap a setting?",
  "status": "decided",
  "key": "roles.local-model.slot-cap-setting",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "options": [
    {
      "label": "setting-default-2",
      "summary": "a daemon setting, default 2; raise only after S2136 data shows turns well under the 30 min timeout"
    },
    {
      "label": "constant",
      "summary": "keep LocalSlotCap"
    }
  ],
  "recommendation": {
    "label": "setting-default-2"
  },
  "decision": "setting-default-2",
  "rationale": "Jon chose this option in an AskUserQuestion batch on the local-concurrency brief (docs/review-2026-12-20-local-concurrency.md).",
  "refs": [
    "S2136"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

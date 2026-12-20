---
{
  "id": 1341,
  "title": "When does a local run hold its local slot?",
  "status": "decided",
  "key": "roles.local-model.slot-release",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "options": [
    {
      "label": "free-during-waits",
      "summary": "give the slot back during approval waits and pauses only; fix rounds keep it"
    },
    {
      "label": "lifetime",
      "summary": "keep the whole-run reservation (adj 242)"
    }
  ],
  "recommendation": {
    "label": "free-during-waits"
  },
  "decision": "free-during-waits",
  "rationale": "Jon chose this option in an AskUserQuestion batch on the local-concurrency brief (docs/review-2026-12-20-local-concurrency.md).",
  "supersedes": [
    242
  ],
  "refs": [
    "S1405"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "supersedes 242"
    }
  ]
}
---

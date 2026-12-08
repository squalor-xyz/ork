---
{
  "id": 1073,
  "title": "Where does the tick prompt text in the handoff snapshot come from?",
  "status": "decided",
  "key": "state.handoff-tick-prompt",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "S1585, adj 1061.",
  "options": [
    {
      "label": "stored-once",
      "summary": "ork handoff save --prompt FILE stores it; every later save repeats it"
    },
    {
      "label": "per-save",
      "summary": "Tick passes it each time"
    }
  ],
  "recommendation": {
    "label": "stored-once"
  },
  "decision": "stored-once",
  "rationale": "Jon chose: Stored once, repeated",
  "refs": [
    "S1585"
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

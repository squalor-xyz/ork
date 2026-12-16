---
{
  "id": 1248,
  "title": "When does an open owner question interrupt the owner?",
  "status": "decided",
  "key": "questions.blocker-test",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "interactive question, Claude Code session, 2026-12-16",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "options": [
    {
      "label": "nothing-else",
      "summary": "Only when a slot is free and no other ready slice can fill it; a paused run alone does not"
    },
    {
      "label": "paused-run",
      "summary": "Also whenever a started run pauses on a question"
    },
    {
      "label": "release-critical",
      "summary": "Only when it holds up the last slices of the current release"
    }
  ],
  "recommendation": {
    "label": "nothing-else",
    "reasoning": "Keeps work queuing and interrupts only when work stops"
  },
  "decision": "nothing-else",
  "rationale": "Jon chose \"Nothing else can start (Recommended)\"",
  "refs": [
    "S1985"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

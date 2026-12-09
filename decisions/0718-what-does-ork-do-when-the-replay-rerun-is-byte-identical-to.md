---
{
  "id": 718,
  "title": "What does ork do when the replay rerun is byte-identical to the previous round again?",
  "status": "decided",
  "key": "checks.replay-output",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S655: a fix round's failing check output may be a replay of the previous round.",
  "options": [
    {
      "label": "flag-in-brief",
      "summary": "the fix round goes on; Checks failed opens with a possible-replay notice; the implementer runs the failing test itself and reports"
    },
    {
      "label": "pause",
      "summary": "pause for the owner like the rounds pause"
    },
    {
      "label": "flag-then-pause",
      "summary": "flag the first repeat, pause on a second"
    }
  ],
  "recommendation": {
    "label": "flag-in-brief",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "flag-in-brief",
  "rationale": "Owner chose 'Flag in brief' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S655"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

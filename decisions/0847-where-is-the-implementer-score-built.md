---
{
  "id": 847,
  "title": "Where is the implementer score built?",
  "status": "decided",
  "key": "stats.implementer-score-home",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "options": [
    {
      "label": "new-slice",
      "summary": "a new size-S slice after S386 adds the score; S839 and the dashboard show it"
    },
    {
      "label": "fold-s386",
      "summary": "widen S386 to include the score"
    },
    {
      "label": "dashboard-script",
      "summary": "compute it in the dashboard snapshot script only"
    }
  ],
  "recommendation": {
    "label": "new-slice",
    "reasoning": "S386 lands raw usage first; scoring builds on it as ork code."
  },
  "decision": "new-slice",
  "rationale": "Jon in session 2026-12-02 (interactive question): chose 'New slice after S386 (Recommended)'.",
  "refs": [
    "S386",
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

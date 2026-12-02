---
{
  "id": 848,
  "title": "How do we run and measure more local implementer slices while claude-local is 0 for 7?",
  "status": "decided",
  "key": "roles.local-trial-plan",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "options": [
    {
      "label": "s855-then-3",
      "summary": "run S855 (bound thinking) on cloud; once it lands, run 3 size-S specced slices locally with sonnet fallback and compare on the scorecard"
    },
    {
      "label": "local-now",
      "summary": "start a local run on S303 now"
    },
    {
      "label": "two-slots",
      "summary": "raise the local cap to 2 once S855 lands"
    }
  ],
  "recommendation": {
    "label": "s855-then-3",
    "reasoning": "The diagnosis blamed unbounded thinking; measure after it is bounded."
  },
  "decision": "s855-then-3",
  "rationale": "Jon in session 2026-12-02 (interactive question): chose 'S855 first, then 3 local (Recommended)'.",
  "refs": [
    "S855",
    "S841"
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

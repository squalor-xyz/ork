---
{
  "id": 858,
  "title": "What weights make up the 0-100 implementer composite score (S858)?",
  "status": "decided",
  "key": "stats.implementer-score-weights",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 846 chose a scorecard plus a 0-100 composite with fixed documented weights; the weights themselves are the owner's design call (orchestrator brief 2026-12-02). S858 stays unspecced until this is decided.",
  "options": [
    {
      "label": "first-pass-heavy",
      "summary": "Landed 30, first pass 25, fewer fix rounds 15, fewer fix findings 10, no landing fixes 5, no error or lost exits 5, no shape retries 5, time and cost 5 (normalised per slice size)"
    },
    {
      "label": "outcome-only",
      "summary": "Landed 50, first pass 30, fewer fix rounds 20; time, cost and exits shown in the scorecard only"
    },
    {
      "label": "equal",
      "summary": "Equal weight on each of the nine recorded measures"
    }
  ],
  "recommendation": {
    "label": "first-pass-heavy",
    "reasoning": "Landing and passing review the first time are what the owner pays an implementer for; rework and waste lower the score; time and cost count a little so a slow model that lands is not ranked below a fast one that does not. Weights are fixed and documented (adj 846)."
  },
  "decision": "first-pass-heavy",
  "rationale": "Owner chose 'First-pass heavy (Recommended)' in an interactive question, relay session 2026-12-02.",
  "refs": [
    "S858"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

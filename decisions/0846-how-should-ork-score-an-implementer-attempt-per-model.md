---
{
  "id": 846,
  "title": "How should ork score an implementer attempt per model?",
  "status": "decided",
  "key": "stats.implementer-score",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Jon asked for more detailed metrics on how well an implementer does with which model, and whether it can be scored. ork records per role step tokens, cost, effort, times, exit, round, shape retries; per run findings, denials, land_fixes, landed, last_check, human_checks. No reviewer verdicts (adj 826).",
  "options": [
    {
      "label": "scorecard-composite",
      "summary": "raw per-attempt numbers plus a 0-100 composite with fixed documented weights, per model and per slice size"
    },
    {
      "label": "scorecard",
      "summary": "raw per-attempt numbers only"
    },
    {
      "label": "composite",
      "summary": "one 0-100 number only"
    }
  ],
  "recommendation": {
    "label": "scorecard-composite",
    "reasoning": "Raw numbers keep it explainable; the composite ranks at a glance."
  },
  "decision": "scorecard-composite",
  "rationale": "Jon in session 2026-12-02 (interactive question): chose 'Scorecard + composite (Recommended)'.",
  "refs": [
    "S386"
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

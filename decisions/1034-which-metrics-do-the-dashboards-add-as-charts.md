---
{
  "id": 1034,
  "title": "Which metrics do the dashboards add as charts?",
  "status": "decided",
  "key": "ui.dashboard-metrics",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion in the orchestrator session, 2026-12-07 ~07:55 ET",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Gaps found in a review of ork's two dashboard pages.",
  "options": [
    {
      "label": "cap-burndown",
      "summary": "Cloud cap meter and release burndown"
    },
    {
      "label": "landing-rate",
      "summary": "Landings per hour over 7 days with a rate figure"
    },
    {
      "label": "cost-hours",
      "summary": "Cost and hours by role and model as a chart"
    },
    {
      "label": "spec-churn",
      "summary": "Spec-check churn (needs a new row kind)"
    }
  ],
  "recommendation": {
    "text": "cap-burndown, landing-rate",
    "reasoning": "Most watched; cheap from existing data."
  },
  "decision": "cap-burndown, landing-rate and spec-churn (not cost-hours)",
  "rationale": "Jon chose 'Cap meter + burndown', '7-day landing rate' and 'Spec-check churn'; not 'Cost/hours by role'.",
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

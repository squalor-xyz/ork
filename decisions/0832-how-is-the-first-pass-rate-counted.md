---
{
  "id": 832,
  "title": "How is the first-pass rate counted?",
  "status": "decided",
  "key": "stats.report-first-pass",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S839 spec, 2026-12-01. relay-snapshot.py counts first pass as max implementer round == 1 over every run ork still holds, including stopped and failed runs and runs that never reached an implementer. slicer per_run gives outcome, implementer_rounds and fix_rounds per ended run.",
  "options": [
    {
      "label": "pass-runs",
      "summary": "first-pass rate = runs with outcome pass, implementer_rounds >= 1 and fix_rounds == 0, divided by runs with outcome pass and implementer_rounds >= 1"
    },
    {
      "label": "all-runs",
      "summary": "the script's rule: runs whose highest implementer round is 1, divided by all runs"
    }
  ],
  "recommendation": {
    "label": "pass-runs",
    "reasoning": "Stopped runs and spec-check-only runs say nothing about implementer quality; the denominator is printed with the rate."
  },
  "decision": "pass-runs",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Accept all (Recommended)' for adj 825-832; chose the recommendation.",
  "refs": [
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

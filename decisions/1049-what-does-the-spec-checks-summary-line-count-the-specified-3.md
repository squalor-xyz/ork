---
{
  "id": 1049,
  "title": "What does the Spec checks summary line count? The specified \"3 spec checks, 2 re-checks (67%)\" divides slice re-checks by runs, but the chart's rows sum to 4 checks (2 first, 2 re-checks), and no row holds the run count of 3. A run that re-checks 3 slices would read 300%.",
  "status": "decided",
  "key": "ui.spec-churn-unit",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "The ui's report marks this owner finding as a blocker.\nQuestion: What does the Spec checks summary line count? The specified \"3 spec checks, 2 re-checks (67%)\" divides slice re-checks by runs, but the chart's rows sum to 4 checks (2 first, 2 re-checks), and no row holds the run count of 3. A run that re-checks 3 slices would read 300%.\nOptions:\n1. slice-checks: count each slice a run names, so the example reads \"14 days: 4 spec checks, 2 re-checks (50%), 1 failed run.\"\n2. runs: add a runs count to spec_day and count a run as a re-check when it names any slice seen before, so the line stays \"3 spec checks, 2 re-checks (67%), 1 failed.\" but differs from the chart's totals\nRecommend: 1 - the line then matches the chart, needs no new field and cannot pass 100%",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-07: What does the Spec checks summary line count? The specified \"3 spec checks, 2 re-checks (67%)\" divides slice re-checks by runs, but the chart's rows sum to 4 checks (2 first, 2 re-checks), and no row holds the run count of 3. A run that re-checks 3 slices would read 300%.",
  "refs": [
    "S1506"
  ],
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

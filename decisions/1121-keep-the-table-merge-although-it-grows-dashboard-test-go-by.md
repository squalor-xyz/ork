---
{
  "id": 1121,
  "title": "Keep the table merge although it grows dashboard_test.go by 28 lines?",
  "status": "decided",
  "key": "tests.dashboard-table-merge",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "Question: Keep the table merge although it grows dashboard_test.go by 28 lines?\nOptions:\n1. Keep: the merge is done as the spec asks; one test function per family, subtests per case.\n2. Revert: drop the merge, since it adds lines and a large re-indentation diff for no saving, and look at deleting the script-marker tests (TrendsScript, TrendsAxisLabels, ModelPanelScript) under a separate rule review.\nRecommend: 2 - the slice goal is fewer lines, and this merge adds churn without removing any test.\nDecision key: tests.dashboard-table-merge",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-10: Keep the table merge although it grows dashboard_test.go by 28 lines?",
  "refs": [
    "S1713"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---

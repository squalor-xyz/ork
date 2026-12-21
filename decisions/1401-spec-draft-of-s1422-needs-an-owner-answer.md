---
{
  "id": 1401,
  "title": "Spec draft of S1422 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1422-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-21",
  "context": "Question: S1422 duplicates the landed S1452; retire it or keep it?\nOptions:\n1. Retire: retire S1422 as a duplicate of S1452, as S1452's Not in this slice says.\n2. Keep as verification: keep the slice and run only the existing empty-round tests, with no code change.\n3. Widen: keep the slice and add a new requirement, for example a report to the orchestrator in place of the implementer feedback. That is a design change the owner must specify.\nRecommend: 1 - the behaviour exists and is tested, and S1452 already marks S1422 for retirement.\nDecision key: tool-feedback.empty-round-duplicate",
  "refs": [
    "S1422"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    }
  ]
}
---

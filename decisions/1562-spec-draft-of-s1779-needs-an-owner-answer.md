---
{
  "id": 1562,
  "title": "Spec draft of S1779 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1779-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which tests should Unreached changes run in importing packages?\nRoutine: yes\nOptions:\n1. Slice tests only: run only the tests the slice added or changed in direct importers, which matches how the own package is counted.\n2. All importer tests: run the whole test suite of each direct importer, which also finds older tests but is much slower and changes the rule that older tests are not counted.\nRecommend: 1 - it covers the reported case at low cost and keeps the current counting rule.\nDecision key: review.unreached-importer-tests",
  "decision": "review.unreached-importer-tests: 1 - Slice tests only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1779 needs an owner answer",
  "refs": [
    "S1779"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

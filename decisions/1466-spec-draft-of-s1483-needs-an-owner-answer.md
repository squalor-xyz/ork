---
{
  "id": 1466,
  "title": "Spec draft of S1483 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1483-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "S1941 already delivered the behavior S1483 asks for. The sections above cover only the optional command-level tests.\n\nQuestion: Close S1483 as already fixed by S1941, or keep it to add two command-level tests?\nOptions:\n1. Close: drop S1483 as covered by S1941, with no code or test change.\n2. Add tests: keep S1483 as a test-only slice with one exit 2 test each for wave suggest and wave spec-ahead.\nRecommend: 1 - both commands use the client that TestPlanParallelEmptyPlanExitsTwo already covers, and adj 1116 cuts tests that repeat another level's check.",
  "refs": [
    "S1483"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---

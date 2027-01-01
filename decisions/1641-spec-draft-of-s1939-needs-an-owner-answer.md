---
{
  "id": 1641,
  "title": "Spec draft of S1939 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1939-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Should S1939 remove the exact fixture-list pins, or keep them and have ork list the test file?\nRoutine: yes\nThe title asks ork to list the tests. S1886 already removed two of the three pins. The existing spec-check finding (`cliFixtureFindings`) could name `internal/engine/clifixtures_test.go`, but from Implement text it cannot reliably tell whether a new fixture maps a pinned file.\nOptions:\n1. Remove pins: the tests require their named fixtures and allow more, so nothing has to be listed; test-only change.\n2. List the file: keep the exact pins and add a spec-check line naming the test file for every new fixture missing it in Files, including fixtures that break no pin.\n3. Both: remove the pins and also add the spec-check line, which would then rarely matter.\nRecommend: 1 - it removes the cause with no new engine code, and the table-wide loop in `TestCLIFixturesFor` still guards the lookup.\nDecision key: tests.fixture-pins",
  "decision": "tests.fixture-pins: 1 - Remove pins",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1939 needs an owner answer",
  "refs": [
    "S1939"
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

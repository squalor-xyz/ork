---
{
  "id": 1122,
  "title": "Keep helper-level t.Parallel in internal/engine tests, or make it explicit per test?",
  "status": "decided",
  "key": "tests.engine-parallel-helpers",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "Question: Keep helper-level t.Parallel in internal/engine tests, or make it explicit per test?\nOptions:\n1. accept: keep parallel(t) inside the fixture helpers as landed\n2. explicit: follow-up slice scripts a first-line t.Parallel() per test and drops parallel() from helpers\nRecommend: 1 - criteria met, misuse panics loudly, the helper comments explain the rule\nDecision key: tests.engine-parallel-helpers",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-10: Keep helper-level t.Parallel in internal/engine tests, or make it explicit per test?",
  "refs": [
    "S1718"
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

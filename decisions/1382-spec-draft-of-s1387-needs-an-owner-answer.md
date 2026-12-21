---
{
  "id": 1382,
  "title": "Spec draft of S1387 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1387-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: S1387 duplicates S1481: retire it or name a remaining gap?\nOptions:\n1. Retire: close S1387 as covered by S1481, which already makes a `-run` row that matches no test red at run time.\n2. Spec-time warning: add a lint that warns when a `-run` pattern names a test or subtest that cannot be resolved before the row runs. The owner would first have to say what the lint resolves against, for example subtests built from scenario files.\n3. Other gap: the owner names the case S1481 misses, such as `-json`, a `^$` pattern, or a non-`go test` runner.\nRecommend: 1 - the reviewer's own evidence is the S1481 failure, and the S1481 code and design text exist. The spec-time lint in option 2 would need a design the evidence does not support.\nDecision key: checks.vacuous-run-pattern",
  "decision": "1 retire",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1387"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---

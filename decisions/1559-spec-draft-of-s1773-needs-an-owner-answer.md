---
{
  "id": 1559,
  "title": "Spec draft of S1773 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1773-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How does ork recognize an existing golden test for the duplicate flag?\nRoutine: yes\nOptions:\n1. Name: a top-level test whose name contains Golden; it needs only the failed names from the run, and misses a golden test named otherwise.\n2. Name or body: also parse every test file in the package and count a test that calls a golden helper or names a golden path; it finds more, and needs a heuristic that reads unchanged files.\n3. Any existing test: flag an added test that fails with any existing test; it needs no golden rule, and flags far more tests that are not duplicates.\nRecommend: 1 - the golden tests seen in this repo's internal packages mostly carry Golden in the name, including the one in the S1760 evidence, and the flag is only advisory.\nDecision key: baseoverlay.golden-test-id",
  "decision": "baseoverlay.golden-test-id: 1 - Name",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1773 needs an owner answer",
  "refs": [
    "S1773"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---

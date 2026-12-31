---
{
  "id": 1534,
  "title": "Spec draft of S1657 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1657-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Where should the check for hand-inserted runs on a restarted daemon live?\nRoutine: yes\nThe pattern names a private field of ork's own daemon. A search of the current daemon tests found no hand insert into a restarted daemon, so the check guards future slices.\nOptions:\n1. repo-test: a test-only Go source scan in internal/daemon, as S1932 did for the landing lock\n2. engine-finding: a finding in ork's engine that flags added test lines in the gate brief\n3. drop: retire the slice and add no check\nRecommend: 1 - it runs in every go test, needs no product code and keeps ork's internals out of the engine\nDecision key: tests.restart-stand-in-check",
  "decision": "tests.restart-stand-in-check: 1 - repo-test",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1657 needs an owner answer",
  "refs": [
    "S1657"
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

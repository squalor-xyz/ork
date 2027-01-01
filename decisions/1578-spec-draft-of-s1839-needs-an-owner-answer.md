---
{
  "id": 1578,
  "title": "Spec draft of S1839 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1839-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should the round check learn whether node-gated tests ran or skipped?\nRoutine: yes\nOptions:\n1. Lookup and name: ork looks up node on the check PATH and names the Go tests that look it up, with no extra test run\n2. Rerun verbose: ork also runs those tests alone with -v and logs PASS, SKIP or FAIL for each, at the cost of an extra test run per check\nRecommend: 1 - it is cheap and deterministic and removes the silent skip, though it says only whether node was there, not that each test ran\nDecision key: checks.node-gated-report",
  "decision": "checks.node-gated-report: 1 - Lookup and name",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1839 needs an owner answer",
  "refs": [
    "S1839"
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

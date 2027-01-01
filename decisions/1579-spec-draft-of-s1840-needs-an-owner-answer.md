---
{
  "id": 1579,
  "title": "Spec draft of S1840 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1840-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Retire S1840 as a duplicate of S1829 and S1839?\nRoutine: yes\nS1829 (landed) runs node-gated tests where the project's node is installed. S1839 (open) reports when they skip. The one thing neither does is single out the tests a slice newly adds.\nOptions:\n1. Retire as duplicate: no code; retire S1840 after S1839 lands\n2. Mark added tests: after S1839, also name on its own log line the node-gated tests that the slice's diff adds\nRecommend: 1 - S1839 already names every node-gated test, so a second line for added ones gives little\nDecision key: checks.node-gated-added",
  "decision": "checks.node-gated-added: 1 - Retire as duplicate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1840 needs an owner answer",
  "refs": [
    "S1840"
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

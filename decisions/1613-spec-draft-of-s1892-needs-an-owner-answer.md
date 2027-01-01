---
{
  "id": 1613,
  "title": "Spec draft of S1892 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1892-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How does a spec say a backticked test name in Failing tests is only example input?\nRoutine: yes\nThe title allows either a marker or an earlier report. An earlier report alone cannot tell an example name from a test that is not written yet, because both are undeclared before the round.\nOptions:\n1. Suffix marker: write (example) right after the name; the round check skips that occurrence, and the spec prompts describe it.\n2. Skip case lines: the round check ignores names on indented lines under a test entry; no new syntax, but real tests listed as nested items stop being checked.\n3. Report only: keep the check as is and have the spec prompts tell authors to leave example names out of backticks; no code change to the check.\nRecommend: 1 - it is explicit, mirrors the (new) marker in Files and cannot silently drop a real test.\nDecision key: spec.example-test-names",
  "decision": "spec.example-test-names: 1 - Suffix marker",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1892 needs an owner answer",
  "refs": [
    "S1892"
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

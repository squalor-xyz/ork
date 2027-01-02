---
{
  "id": 1683,
  "title": "Spec draft of S2022 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2022-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: How should another project's brief treat a citation written as \"ork adj N\"?\nRoutine: yes\nOptions:\n1. mark-external: list it as external and look nothing up; the ork project is the one whose go.mod names the ork module, and `ork api spec --json` gains an `external` list.\n2. resolve-in-ork: read record N from the decision log of the registered ork project and show its title and status, falling back to external when none is registered.\nRecommend: 1 - it stops the wrong lookup without reading another project's log or needing the registry in `ork api spec`.\nDecision key: spec.foreign-adj-cite",
  "decision": "spec.foreign-adj-cite: 1 - mark-external",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2022 needs an owner answer",
  "refs": [
    "S2022"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---

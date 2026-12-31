---
{
  "id": 1529,
  "title": "Spec draft of S1633 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1633-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Should ork api sym accept --match, or should the error and brief point to its PATH arguments?\nRoutine: yes\nOptions:\n1. path-hint: sym gets no flag; the `--match` error and the Helpers section say to narrow with PATH arguments.\n2. sym-match: add `--match TEXT` to sym, keeping only definitions whose file path contains TEXT.\n3. brief-only: change only the Helpers sentence and leave the flag error as it is.\nRecommend: 1 - PATH arguments already do the narrowing the report tried, and the hint also helps a role that tries the flag anyway.\nDecision key: api.sym-match",
  "decision": "api.sym-match: 1 - path-hint",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1633 needs an owner answer",
  "refs": [
    "S1633"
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

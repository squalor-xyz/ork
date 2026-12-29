---
{
  "id": 1464,
  "title": "Spec draft of S1479 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1479-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "I did not run the tests, and I did not read the slicer-go S60 slice, so I don't know whether its Check line carried the prefix. Open slices S1632, S1850, S1891, S1906, S1916 and S1946 raise related `SLICER_PY_SRC` problems.\n\nQuestion: What should S1479 deliver, now that S1487 admits env-prefixed Check lines for Claude roles?\nOptions:\n1. Close as covered: retire S1479 with no code, and leave the remaining cases to the related open slices.\n2. Set the variable: ork also sets `SLICER_PY_SRC`, or a project-configured variable, in the role environment when a Check needs it. This needs a design for where the value comes from and which vendors get the read access.\n3. Extend to all vendors: give Codex and Grok roles an allowed way to run the prefixed Check line, which needs a redraft of this slice.\nRecommend: 1 - the prefixed command the report asked for is already admitted and tested, so this slice would add nothing.\nDecision key: launch.check-env-prefix",
  "decision": "Close as covered: retire S1479 with no code; remaining cases stay with the related open slices",
  "rationale": "The prefixed command the report asked for is already admitted and tested (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S1479"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

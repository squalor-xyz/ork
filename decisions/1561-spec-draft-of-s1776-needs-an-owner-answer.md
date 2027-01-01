---
{
  "id": 1561,
  "title": "Spec draft of S1776 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1776-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Which unreached ranges count as error-return branches of I/O calls?\nRoutine: yes\nOptions:\n1. Any error return: label a body that only returns the checked error, whatever call produced it; no type information needed, but a failed parse or validation is labelled too.\n2. Known I/O packages: label only when the error comes from a call into a fixed list such as os, io, net or os/exec; it misses project methods like the Slices.Get and queries.TopLevel in the evidence.\n3. Type-checked trace: follow each call through type information to see whether it reaches I/O; most exact, but much more work and run time.\nRecommend: 1 - it covers both cases in the evidence with a parse of one file, and the label hides nothing.\nDecision key: review.unreached-error-label",
  "decision": "review.unreached-error-label: 1 - Any error return",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1776 needs an owner answer",
  "refs": [
    "S1776"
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

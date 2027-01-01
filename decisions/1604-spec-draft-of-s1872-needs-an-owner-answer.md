---
{
  "id": 1604,
  "title": "Spec draft of S1872 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1872-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which error-only branches should S1872 label, beyond S1776's error returns?\nRoutine: yes\nOptions:\n1. Skips only: label a one-statement body that continues, breaks or returns only empty values, under its own \"error-skip branch only\" label.\n2. Any other body: label every other error-check body too, including ones that log, record a notice or return a different error, which can hide behaviour worth testing.\nRecommend: 1 - it covers the skip branches in the evidence and leaves bodies that do real work unlabelled.\nDecision key: review.unreached-error-skip",
  "decision": "review.unreached-error-skip: 1 - Skips only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1872 needs an owner answer",
  "refs": [
    "S1872"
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

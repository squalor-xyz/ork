---
{
  "id": 1661,
  "title": "Spec draft of S1970 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1970-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which backticked spans does the reply-sequence advisory treat as an error-message prefix?\nRoutine: yes\nOptions:\n1. in-placeholder: skip a span with the word `in` followed by a placeholder (`NAME`, `%s`); it covers the reported form with or without a colon.\n2. trailing-colon: skip a span with a field that ends in a colon; it misses `slicer note in NAME` and drops real spans such as a commit message with `S1:`.\n3. both: skip on either shape; it catches more message forms at a higher risk of hiding a real command.\nRecommend: 1 - it matches the reported case narrowly, and the advisory loses no real command that I found.\nDecision key: spec-check.reply-error-prefix",
  "decision": "spec-check.reply-error-prefix: 1 - in-placeholder",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1970 needs an owner answer",
  "refs": [
    "S1970"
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

---
{
  "id": 1624,
  "title": "Spec draft of S1912 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1912-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork surface a doc comment that a new func took from the func below it?\nRoutine: yes\nOptions:\n1. Advisory section: list it in the reviewer and gate briefs and never block, like Repeated comment blocks.\n2. Blocking check: turn the round check red until the comment is back above its func, which saves a reviewer finding but stops the run on a deliberate comment move.\nRecommend: 1 - it matches the other diff-text checks, and a func split can move a comment on purpose.\nDecision key: review.displaced-doc-comments",
  "decision": "review.displaced-doc-comments: 1 - Advisory section",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1912 needs an owner answer",
  "refs": [
    "S1912"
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

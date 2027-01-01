---
{
  "id": 1576,
  "title": "Spec draft of S1837 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1837-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1837 nearly repeats the landed S1827. What is left for it to do?\nRoutine: yes\nS1827 (same source, adj 1135) changed the implementer, lead and part prompts only. The local implementer prompt is 5,499 bytes against a tested limit of 5,500.\nOptions:\n1. reviewer-brief: the reviewer's Refuted claim section makes the reviewer name the uncovered steps, for every implementer vendor\n2. reviewer-and-local: option 1, plus the S1827 rule in the local implementer prompt, cutting other text there to stay within the limit\n3. retire: close S1837 as a duplicate of S1827 and change nothing\nRecommend: 1 - one string closes the path that retires a whole slice, without trimming the local prompt\nDecision key: engine.refuted-uncovered-steps",
  "decision": "engine.refuted-uncovered-steps: 1 - reviewer-brief",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1837 needs an owner answer",
  "refs": [
    "S1837"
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

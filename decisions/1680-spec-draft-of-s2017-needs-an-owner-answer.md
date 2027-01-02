---
{
  "id": 1680,
  "title": "Spec draft of S2017 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2017-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: Which missing paths count as created by the slice and drop out of Reference paths not found?\nRoutine: yes\nOptions:\n1. ignored-and-in-implement: git ignores the path and the Implement section names it, with no guess about the verb.\n2. any-ignored: every missing path that git ignores is dropped, whether or not Implement names it.\n3. creating-wording: the path is ignored and an Implement step uses a word such as record or write next to it.\nRecommend: 1 - it is deterministic and still reports an ignored path that no step mentions; the cost is that an ignored path Implement only reads is also dropped.\nDecision key: spec.bare-ref-ignored-paths",
  "decision": "spec.bare-ref-ignored-paths: 1 - ignored-and-in-implement",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2017 needs an owner answer",
  "refs": [
    "S2017"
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

---
{
  "id": 1570,
  "title": "Spec draft of S1795 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1795-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Should an open item with this slice's adj key be listed under Likely duplicates when its title does not match?\nRoutine: yes\nOptions:\n1. List it: a shared tool-feedback key puts the item under Likely duplicates whatever its title says.\n2. Mark only: add the sentence only to items that the title or Why rules already list.\nRecommend: 1 - a shared key is stronger evidence of a duplicate than similar wording, and option 2 would miss a reworded twin.\nDecision key: direction.shared-key-listing\n\nQuestion: How should the orchestrator learn that it can close the shared-key item?\nRoutine: yes\nOptions:\n1. Brief line: the item's line asks the reviewer or architect to name it in their report, and ork writes no tracking.\n2. Landing note: ork also records a note naming the duplicate on the slice when it lands, which adds landing code and tests.\nRecommend: 1 - it does what the title asks with a text change only, though it relies on the role passing the item on.\nDecision key: direction.shared-key-close",
  "decision": "direction.shared-key-listing: 1 - List it\ndirection.shared-key-close: 1 - Brief line",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1795 needs an owner answer",
  "refs": [
    "S1795"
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

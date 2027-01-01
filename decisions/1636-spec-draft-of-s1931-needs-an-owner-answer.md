---
{
  "id": 1636,
  "title": "Spec draft of S1931 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1931-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: What should ork do when a spec draft would leave the slice's Files section empty?\nRoutine: yes\nOptions:\n1. Refuse the draft: treat it as a shape error, resume the role once with the reason, then fail the draft and write nothing.\n2. Fill Files: build the list from the backticked paths in Implement and Failing tests and apply it with the other sections.\n3. Hold the apply: keep the draft and show it, but put a problem on every section so none can be applied.\nRecommend: 1 - the role can fix its own list, while paths taken from prose can include files the slice only cites and miss ones it changes.\nDecision key: draft.empty-files",
  "decision": "draft.empty-files: 1 - Refuse the draft",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1931 needs an owner answer",
  "refs": [
    "S1931"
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

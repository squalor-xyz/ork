---
{
  "id": 1659,
  "title": "Spec draft of S1968 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1968-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: What should ork do with a drafted Go command when the project has no Go module?\nRoutine: yes\nOptions:\n1. Block: report a problem on the drafted Check section, so it cannot be applied until it is redrafted or written by hand.\n2. Warn: report an advisory problem and still let the section be applied.\n3. Drop: remove the backticks from the Go commands, so the section applies and ork does not run them.\nRecommend: 1 - a wrong command never reaches the spec, and ork does not guess a replacement or silently remove a check.\nDecision key: draft.check-no-go-module",
  "decision": "draft.check-no-go-module: 1 - Block",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1968 needs an owner answer",
  "refs": [
    "S1968"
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

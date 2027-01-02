---
{
  "id": 1651,
  "title": "Spec draft of S1955 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1955-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "The feedback asks for something inside ainal's check script. ork could only act on it by adding a new way for a check command to report its steps, which is more than the feedback shows a need for.\n\nQuestion: Should S1955 change ork, when the pinned-tools step it names is part of ainal's check script?\nRoutine: yes\nOptions:\n1. Close it: no ork change; close the slice as not ork work, and leave ainal's script to ainal.\n2. Step names: ork defines a line a check script prints to name its current step, and a red round check names that step in its reason and fix-round brief. This is a new interface, and the slice needs a fresh spec.\nRecommend: 1 - the failure comes from files ork does not own, and the brief already shows the end of the check output.\nDecision key: checks.step-names",
  "decision": "checks.step-names: 1 - Close it",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1955 needs an owner answer",
  "refs": [
    "S1955"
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

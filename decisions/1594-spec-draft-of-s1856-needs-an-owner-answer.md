---
{
  "id": 1594,
  "title": "Spec draft of S1856 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1856-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: When a UI pass runs again, should ork keep its earlier renders or only say they were cleared?\nRoutine: yes\nOptions:\n1. Say it was cleared: keep emptying the directory and tell every later UI pass in the brief to write its renders again.\n2. Keep on resume: do not empty the directory when the attempt resumes the UI session in the same round, and say the files are still there.\n3. Keep a copy: move the old files to a sibling directory and name it in the brief, so the role can copy back the ones that still hold.\nRecommend: 1 - the card then never shows a view from before a tree change, at the cost of rendering again.\nDecision key: ui.renders-on-rerun",
  "decision": "ui.renders-on-rerun: 1 - Say it was cleared",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1856 needs an owner answer",
  "refs": [
    "S1856"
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

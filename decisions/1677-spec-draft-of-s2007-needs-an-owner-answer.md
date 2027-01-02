---
{
  "id": 1677,
  "title": "Spec draft of S2007 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2007-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: Which daemon exits should carry an unfinished CI watch to the next daemon?\nRoutine: yes\nOptions:\n1. Rebuild only: save unfinished watches only when the daemon exits to rebuild itself; a stop, an idle exit or a crash still ends them, as S1900 has it.\n2. Any restart: keep the state file current at each watch start and finish, so the next daemon resumes after a rebuild, stop, idle exit or crash.\nRecommend: 1 - it matches the slice title and changes nothing else about how a daemon close ends a watch.\nDecision key: ci.watch-resume",
  "decision": "ci.watch-resume: 1 - Rebuild only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2007 needs an owner answer",
  "refs": [
    "S2007"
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

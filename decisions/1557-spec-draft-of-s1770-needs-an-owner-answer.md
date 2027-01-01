---
{
  "id": 1557,
  "title": "Spec draft of S1770 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1770-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Which briefs list the side-effect Python modules when a slice names python3 -I\nRoutine: yes\nOptions:\n1. Reviewer and gate: only the roles that probe the built program get the list.\n2. All four script roles: reviewer, gate, spec check and spec draft get it, so a spec can also name these cases in its tests.\nRecommend: 1 - the report came from a reviewer probing built code, and this keeps the spec briefs shorter.\nDecision key: roles.side-effect-probe-brief",
  "decision": "roles.side-effect-probe-brief: 1 - Reviewer and gate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1770 needs an owner answer",
  "refs": [
    "S1770"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---

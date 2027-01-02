---
{
  "id": 1643,
  "title": "Spec draft of S1944 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1944-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which roles and packages get a ready probe overlay in the brief?\nRoutine: yes\nOptions:\n1. Reviewer, changed packages: the reviewer brief lists one overlay for each package with a changed Go file; other packages keep the two-file recipe.\n2. Reviewer and gate, changed packages: the gate brief also lists them, although the gate prompt has no probe recipe today.\n3. Reviewer, every package: ork writes an overlay for each package in the worktree, which makes the brief much longer.\nRecommend: 1 - it matches the slice title and covers the packages a review most often probes.\nDecision key: roles.probe-overlay",
  "decision": "roles.probe-overlay: 1 - Reviewer, changed packages",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1944 needs an owner answer",
  "refs": [
    "S1944"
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

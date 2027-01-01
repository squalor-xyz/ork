---
{
  "id": 1567,
  "title": "Spec draft of S1790 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1790-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "A slash-star glob always matches a `..` operand at the pattern level, so a pinned glob always answers \"matches\". Since S1791, cloud Claude roles also get deny rules that refuse `..` for `cmp`, `diff`, `cp` and `python3 -I`. The claude-local hook also path-checks `..` words (`internal/agent/claude/pretool.go`, `Evaluate`).\n\nQuestion: Should the `..` probe report only the pattern match, or also whether ork would refuse the command?\nRoutine: yes\nOptions:\n1. Pattern only: show the matching command, with one fixed sentence that a deny rule or the hook may still refuse it\n2. Also enforcement: compute for each probe whether the cloud deny rules and the claude-local hook refuse it, which needs those checks made callable from the engine\nRecommend: 1 - it covers the reported gap (the comment did not name `..`) and stays a small text-only check like the rest of the section\nDecision key: roles.glob-grant-dotdot-probe",
  "decision": "roles.glob-grant-dotdot-probe: 1 - Pattern only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1790 needs an owner answer",
  "refs": [
    "S1790"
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

---
{
  "id": 1298,
  "title": "Spec draft of S1184 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1184-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: Which spec write should a decision's date be compared with?\nadj stores only the decided date, so a same-day decision counts in both options. With option 1, any later edit can hide a record, even an edit that does not take the record into account.\nOptions:\n1. last-edit: the newest edit or promote of any section\n2. implement-write: the newest write of the Implement section, where a promote counts as a write\nRecommend: 2 - an edit to Files or Check does not hide a record that may contradict an Implement step\nDecision key: roles.dependency-decision-time\n\nQuestion: Where should the dependency-decision lines appear?\nThe draft covers the spec draft and spec check briefs. Options 2 and 3 add files and tests to this slice.\nOptions:\n1. spec-briefs: only the spec draft and spec check briefs\n2. spec-briefs-and-api: also `ork api spec`, in text and JSON\n3. all-briefs: also `ork api spec` and the Cited decisions section of run role briefs\nRecommend: 2 - the spec roles reprint their key lines with `ork api spec`, and the S881 lines already appear in both places\nDecision key: roles.dependency-decision-surfaces",
  "decision": "roles.dependency-decision-time = 2, implement-write: the newest write of the Implement section, where a promote counts. roles.dependency-decision-surfaces = 2, spec-briefs-and-api: also ork api spec, in text and JSON.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1184"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1593,
  "title": "Spec draft of S1855 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1855-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1817 already flags the reported one-line case; should S1855 cover the rewrapped case or be closed?\nRoutine: yes\nS1817's Whitespace drift section flags the reported edit, but skips hunks whose removed and added line counts differ. No reported case of the rewrapped form is on hand.\nOptions:\n1. comma-unequal: add a comma-only rule for hunks with unequal line counts, in the existing Whitespace drift section.\n2. close-covered: retire S1855 as covered by S1817, with no code change. The drafted sections then do not apply.\nRecommend: 1 - adding a flag often rewraps a long usage string, which the current check skips, and the rule is small and narrow.\nDecision key: review.comma-drift-unequal",
  "decision": "review.comma-drift-unequal: 1 - comma-unequal",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1855 needs an owner answer",
  "refs": [
    "S1855"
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

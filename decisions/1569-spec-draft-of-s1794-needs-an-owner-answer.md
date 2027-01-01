---
{
  "id": 1569,
  "title": "Spec draft of S1794 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1794-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "S1787 skips only a one-word quoted path. The slice title names the last word of a quoted Bash(...) entry, but middle words of the same entry are refused the same way. adj 1148 speaks of any Go string literal.\n\nQuestion: Which words of a multi-word quoted literal should the cited-path check skip when missing?\nRoutine: yes\nOptions:\n1. bash-entry: every word inside a double-quoted Bash(...) literal\n2. last-word: only the last word of a quoted Bash(...) literal, the one ending in the closing parenthesis and quote\n3. any-literal: every word inside any double-quoted literal in a code span, including quoted shell arguments in Check commands\nRecommend: 1 - it fixes the whole entry form without hiding missing paths in ordinary quoted shell arguments\nDecision key: roles.cited-paths-bash-entry",
  "decision": "roles.cited-paths-bash-entry: 1 - bash-entry",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1794 needs an owner answer",
  "refs": [
    "S1794"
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

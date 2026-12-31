---
{
  "id": 1545,
  "title": "Spec draft of S1715 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1715-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Which backticked names in Failing tests must exist as a test func?\nRoutine: yes\nThe title offers two routes: read only names that stand alone as a test, or let a spec mark a quoted fixture. With option 1 or 2, a name written outside the counted position is no longer checked.\nOptions:\n1. list-head: names in the run of backticked spans that opens a column 0 list item, including several names and a leading file path\n2. first-token: only the first backticked token of a column 0 list item, reusing the entry rule of `failingTestEntries`\n3. fixture-mark: every backticked name stays required unless the spec writes it with a new `fixture:` prefix\nRecommend: 1 - it ignores mentions without new syntax and still reads the multi-name and file-first items that specs already use\nDecision key: checks.named-test-rule",
  "decision": "checks.named-test-rule: 1 - list-head",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1715 needs an owner answer",
  "refs": [
    "S1715"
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

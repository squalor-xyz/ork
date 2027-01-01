---
{
  "id": 1575,
  "title": "Spec draft of S1835 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1835-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1835's example fixture already exists (S1830). What should the rest of the slice do?\nRoutine: yes\nS1767 was a similar case, and it was retired as covered (adj 1555). Options 2 and 3 need a new spec draft, because these sections describe option 1.\nOptions:\n1. Write the rule: add the CLI fixture rule to AGENTS.md next to the TUI one, with no code change.\n2. Flag at spec check: add an engine finding when a slice adds CLI output and Files omits the render test, which needs a heuristic for what counts as a new output state.\n3. Retire as covered: change nothing, and rely on S1830 and the UI pass's existing missing-fixture flag.\nRecommend: 1 - it costs a few sentences and gets the fixture written at implement time, including when the render test is edited and the UI flag stays off.\nDecision key: process.cli-render-fixtures",
  "decision": "process.cli-render-fixtures: 1 - Write the rule",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1835 needs an owner answer",
  "refs": [
    "S1835"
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

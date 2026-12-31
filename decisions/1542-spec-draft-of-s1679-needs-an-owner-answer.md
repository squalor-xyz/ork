---
{
  "id": 1542,
  "title": "Spec draft of S1679 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1679-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should ork pick which of cli.go's fixtures a diff changes?\nRoutine: yes\nThe declared table (adj 729) maps whole files, so this only narrows what the brief names for `cli.go`.\nOptions:\n1. Usage text only: when every changed line is inside `usageTemplate`, name `help` and the matching `-help` fixtures; any other diff keeps the full list.\n2. Per declaration: extend the table so each `cli.go` fixture lists the declarations it prints, and name the fixtures of the changed declarations.\nRecommend: 1 - it covers the reported case without a new table to maintain, and it falls back to the full list when unsure.\nDecision key: ui.cli-fixture-usage",
  "decision": "ui.cli-fixture-usage: 1 - Usage text only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1679 needs an owner answer",
  "refs": [
    "S1679"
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

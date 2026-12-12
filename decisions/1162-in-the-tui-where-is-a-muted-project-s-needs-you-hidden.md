---
{
  "id": 1162,
  "title": "In the TUI, where is a muted project's Needs you hidden?",
  "status": "decided",
  "key": "ui.muted-project-tui-scope",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Question: In the TUI, where is a muted project's Needs you hidden?\nOptions:\n1. aggregate: the \"Needs you\" list and its count skip it, and its sidebar row shows no needs-you number and is not ranked first; selecting the project still lists its rows\n2. list: only the \"Needs you\" list and its count skip it; its sidebar number, ranking and own view are unchanged\n3. everywhere: its own view and its sidebar number are hidden too, including runs that wait for approval or are paused\nRecommend: 1 - it removes the noise and you can still act on the project's runs when you open it; step 5 as written hides the rows even in its own view while the sidebar number (`projectState.needs`, `internal/tui/model.go:91`) still counts them\nDecision key: ui.muted-project-tui-scope",
  "decision": "aggregate: the \"Needs you\" list and its count skip it, and its sidebar row shows no needs-you number and is not ranked first; selecting the project still lists its rows",
  "rationale": "Answered in ork on 2026-12-12: In the TUI, where is a muted project's Needs you hidden? (S1204)",
  "refs": [
    "S1204"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1532,
  "title": "Spec draft of S1652 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1652-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Some existing fixtures already have wide lines: show.txt has a 679-column line, projects-set-refusals.txt a 620-column line and status-engine.txt a 175-column line. Every option skips echoed command lines and web page fixtures.\n\nQuestion: Which CLI renders should the over-80-column card warning check?\nRoutine: yes\nOptions:\n1. changed-views: only fixtures that ork's table maps to a changed internal/cli file, plus fixtures the slice adds\n2. all-fixtures: every CLI fixture render the UI pass wrote, including unchanged views that are already wide\n3. added-output: only wide lines that hold an output string the diff adds\nRecommend: 1 - it catches the reported auto-status case without flagging the wide default views on unrelated slices\nDecision key: ui.wide-render-scope",
  "decision": "ui.wide-render-scope: 1 - changed-views",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1652 needs an owner answer",
  "refs": [
    "S1652"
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

---
{
  "id": 1161,
  "title": "Does a muted project also leave the web dashboard (ork dashboard)?",
  "status": "decided",
  "key": "ui.muted-project-dashboard",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Question: Does a muted project also leave the web dashboard (ork dashboard)?\nOptions:\n1. skip: the dashboard's Needs you table and needs-you counts leave out a muted project's open records, held items and spec questions, as `ork status` does\n2. keep: the web dashboard is unchanged; the mute applies only to `ork status` and the TUI\nRecommend: 1 - the slice title names the dashboard Needs you list and counts, but no Implement step or file covers it (`internal/daemon/dashpublish.go` copies every ask and the daemon's `NeedsYou` count)\nDecision key: ui.muted-project-dashboard",
  "decision": "skip: the dashboard's Needs you table and needs-you counts leave out a muted project's open records, held items and spec questions, as `ork status` does",
  "rationale": "Answered in ork on 2026-12-12: Does a muted project also leave the web dashboard (ork dashboard)? (S1204)",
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

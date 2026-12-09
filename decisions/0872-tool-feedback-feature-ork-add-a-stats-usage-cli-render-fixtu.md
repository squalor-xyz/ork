---
{
  "id": 872,
  "title": "Tool feedback (feature, ork): add a stats-usage CLI render fixture so the UI pass need not render the view through a go ",
  "status": "decided",
  "key": "tool-feedback.ork-b84e275f",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: add a stats-usage CLI render fixture so the UI pass need not render the view through a go test -overlay scratch test\nRole: ui\nRun: ork-20261202-040130-03946382\nProject: ork\nItem: S386\nEvidence: the brief says no render fixture prints the new strings in internal/cli/stats.go; I used `go test -overlay` with a scratch test that calls usageApp",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "decision": "file",
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file 872, drop 877 and 885",
  "refs": [
    "S386"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 874,
  "title": "Tool feedback (feature, ork): give implementers an allowed way to get the test pass/fail count of go test ./... (for exa",
  "status": "decided",
  "key": "tool-feedback.ork-345dcca9",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: give implementers an allowed way to get the test pass/fail count of go test ./... (for example an ork api command that runs go test -json and prints totals)\nRole: implementer\nRun: ork-20261202-162153-35e6b150\nProject: ork\nItem: S669\nEvidence: the report needs Tests: N passed, M failed but pipes are denied, so the count was summed by hand from git grep -c output across ~320 files",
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
  "decision": "drop",
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): drop as covered by S851 (count-only go test -json reading)",
  "refs": [
    "S669"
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

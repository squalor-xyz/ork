---
{
  "id": 1143,
  "title": "Tool feedback (feature, ork): when a slice adds a node-gated test, have the round check run it where node exists, or rep",
  "status": "open",
  "key": "tool-feedback.ork-0880ea04",
  "created": "2026-12-11",
  "context": "Proposal: when a slice adds a node-gated test, have the round check run it where node exists, or report that it skipped\nRole: gate\nRun: ork-20261211-135537-4b1b1217\nProject: ork\nItem: S1203\nEvidence: TestDashboardTimesUseBrowserZone printed SKIP \"node not on PATH\" in the round 1 and round 2 slice-check logs",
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
  "refs": [
    "S1203"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 1142,
  "title": "Tool feedback (feature, ork): say in the round-check result whether node-gated tests ran or skipped, so a JS behaviour t",
  "status": "decided",
  "key": "tool-feedback.ork-432de483",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-11",
  "decided_at": "2026-12-12",
  "context": "Proposal: say in the round-check result whether node-gated tests ran or skipped, so a JS behaviour test is not silently unverified\nRole: reviewer\nRun: ork-20261211-135537-4b1b1217\nProject: ork\nItem: S1203\nEvidence: TestDashboardTimesUseBrowserZone skips without node in the role sandbox and the round-check log only shows \"ok internal/relayreport 0.301s\"",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1829.",
  "refs": [
    "S1203"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

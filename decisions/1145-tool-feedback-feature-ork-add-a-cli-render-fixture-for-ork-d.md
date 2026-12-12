---
{
  "id": 1145,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for ork daemon status with roles idle and running, so a change to",
  "status": "decided",
  "key": "tool-feedback.ork-93c669bf",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-11",
  "decided_at": "2026-12-12",
  "context": "Proposal: add a CLI render fixture for ork daemon status with roles idle and running, so a change to RolesRunning shows on the approval card\nRole: ui\nRun: ork-20261211-194405-0d332c90\nProject: ork\nItem: S1765\nEvidence: brief lists no daemon-status fixture; internal/cli/daemonstatus.go:144-153 prints roles and main lines that this diff changes for held runs",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1830.",
  "refs": [
    "S1765"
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

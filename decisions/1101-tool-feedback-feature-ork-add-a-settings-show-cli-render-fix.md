---
{
  "id": 1101,
  "title": "Tool feedback (feature, ork): add a settings-show CLI render fixture so the settings views render from code instead of b",
  "status": "decided",
  "key": "tool-feedback.ork-7d507720",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-09",
  "decided_at": "2026-12-12",
  "context": "Proposal: add a settings-show CLI render fixture so the settings views render from code instead of by hand\nRole: ui\nRun: ork-20261209-040202-7c7164e3\nProject: ork\nItem: S1533\nEvidence: brief lists no fixture for internal/cli/settings.go; four added strings had no render",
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
    "S1533"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

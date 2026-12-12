---
{
  "id": 1131,
  "title": "Tool feedback (friction, ork): Find and fix the flaky test that makes a check fail once and pass on the retry",
  "status": "decided",
  "key": "tool-feedback.ork-65005841",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-10",
  "decided_at": "2026-12-12",
  "context": "Proposal: Find and fix the flaky test that makes a check fail once and pass on the retry\nRole: ork\nRun: ork-20261210-185819-6393e8c6, ork-20261210-195610-b5d06c45\nProject: ork\nItem: \nEvidence: flaky-retry: 2 events costing 6.4 minutes in ork run records; runs ork-20261210-185819-6393e8c6, ork-20261210-195610-b5d06c45",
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
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Filed as S1826.",
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

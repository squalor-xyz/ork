---
{
  "id": 1131,
  "title": "Tool feedback (friction, ork): Find and fix the flaky test that makes a check fail once and pass on the retry",
  "status": "open",
  "key": "tool-feedback.ork-65005841",
  "created": "2026-12-10",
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
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    }
  ]
}
---

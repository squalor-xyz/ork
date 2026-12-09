---
{
  "id": 781,
  "title": "Tool feedback (feature, ork): Add a CLI render fixture for ork stats --friction so the approval card shows the new repor",
  "status": "decided",
  "key": "tool-feedback.ork-3233d75f",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Proposal: Add a CLI render fixture for ork stats --friction so the approval card shows the new report\nRole: ui\nRun: ork-20261130-075016-95be2d3a\nProject: ork\nItem: S727\nEvidence: the brief lists internal/cli/stats.go with no fixture, so the friction report reached the UI pass only as test strings in stats_test.go",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S727"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

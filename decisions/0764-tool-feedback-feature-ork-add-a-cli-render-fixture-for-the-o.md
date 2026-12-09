---
{
  "id": 764,
  "title": "Tool feedback (feature, ork): add a CLI render fixture for the ork spec draft session, notices and one section, so UI pa",
  "status": "decided",
  "key": "tool-feedback.ork-caf864ea",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Proposal: add a CLI render fixture for the ork spec draft session, notices and one section, so UI passes can show it on the card\nRole: ui\nRun: ork-20261130-051340-54b18fd7\nProject: ork\nItem: S730\nEvidence: the brief lists \"internal/cli/specdraft.go: none. No fixture prints this file's output\"; the notice lines at internal/cli/specdraft.go:105-107 could only be checked through TestSpecDraftCLIAnswerPrintsNotices",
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
  "rationale": "Duplicate of adj 763 (filed as S743); dropped under Jon's standing delegation of 2026-11-29.",
  "refs": [
    "S730"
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

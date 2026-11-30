---
{
  "id": 796,
  "title": "Tool feedback (feature, ork): when a slice must confirm a binary's flags, put the binary's help text (for example git gr",
  "status": "open",
  "key": "tool-feedback.ork-2e2d1c48",
  "created": "2026-11-30",
  "context": "Proposal: when a slice must confirm a binary's flags, put the binary's help text (for example git grep -h) in the brief, so the implementer and reviewer can confirm them\nRole: reviewer\nRun: ork-20261130-220607-4ef061d3\nProject: ork\nItem: S779\nEvidence: the implementer and the reviewer both could not confirm the -O/--no-index/-f flags because git grep --help and WebSearch are not allowed",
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
    "S779"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    }
  ]
}
---

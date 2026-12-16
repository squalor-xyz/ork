---
{
  "id": 1238,
  "title": "Tool feedback (feature, ork): add an api-moved fixture to TestRenderCLIViews so a UI pass can render the ork api moved t",
  "status": "decided",
  "key": "tool-feedback.ork-a6af7ce8",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Proposal: add an api-moved fixture to TestRenderCLIViews so a UI pass can render the ork api moved text\nRole: ui\nRun: ork-20261216-040328-50f936d8\nProject: ork\nItem: S1963\nEvidence: the brief says \"internal/cli/apimoved.go: none. No fixture prints this file's output\"; I needed a go test -overlay file in my temp directory to read the new text",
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
  "rationale": "Taken under Jon's standing delegation of 2026-11-29: \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation (2026-12-16).",
  "refs": [
    "S1963"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

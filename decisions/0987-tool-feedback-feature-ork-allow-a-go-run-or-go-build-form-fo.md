---
{
  "id": 987,
  "title": "Tool feedback (feature, ork): Allow a go run or go build form for the worktree so implementers can run the CLI directly ",
  "status": "open",
  "key": "tool-feedback.ork-6ad4892f",
  "created": "2026-12-05",
  "context": "Proposal: Allow a go run or go build form for the worktree so implementers can run the CLI directly instead of a throwaway in-package test\nRole: implementer\nRun: ork-20261205-140719-adce0291\nProject: slicer-go\nItem: S24\nEvidence: checking the parity scenario output needed a temporary internal/cli test because go run ./cmd/slicer is not in the allowed forms",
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
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

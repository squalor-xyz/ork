---
{
  "id": 987,
  "title": "Tool feedback (feature, ork): Allow a go run or go build form for the worktree so implementers can run the CLI directly ",
  "status": "decided",
  "key": "tool-feedback.ork-6ad4892f",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~22:20 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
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
  "decision": "file",
  "rationale": "Routine tool-feedback ask; Jon's wave-tick instruction: 'take the recommendation on routine owner questions'. Repeated go build asks from local implementers (slicer-go S56, S64 on 2026-12-05) show the need.",
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1018,
  "title": "Tool feedback (feature, ork): In the base overlays section, mark tests that fail only because a seam they replace is not",
  "status": "decided",
  "key": "tool-feedback.ork-5e122cbd",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "Proposal: In the base overlays section, mark tests that fail only because a seam they replace is not wired on the base, so reviewers do not read that failure as behavior coverage\nRole: reviewer\nRun: ork-20261206-063231-8442d098\nProject: slicer-go\nItem: S68\nEvidence: under overlay-1-api, CompareFails_Warns, WriteFails_Warns and SecondMergeCheckUnderLock failed only because the seam is not wired on the base (merge probe ran 0 times)",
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
  "rationale": "Jon chose 'file' for adj 1018 in the AskUserQuestion batch of 2026-12-06.",
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

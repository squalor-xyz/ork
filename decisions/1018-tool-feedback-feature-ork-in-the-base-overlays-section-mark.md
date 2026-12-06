---
{
  "id": 1018,
  "title": "Tool feedback (feature, ork): In the base overlays section, mark tests that fail only because a seam they replace is not",
  "status": "open",
  "key": "tool-feedback.ork-5e122cbd",
  "created": "2026-12-06",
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
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    }
  ]
}
---

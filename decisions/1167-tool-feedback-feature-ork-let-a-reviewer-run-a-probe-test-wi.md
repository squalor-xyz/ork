---
{
  "id": 1167,
  "title": "Tool feedback (feature, ork): let a reviewer run a probe test with -v without a separate overlay.json write when the bri",
  "status": "open",
  "key": "tool-feedback.ork-5796de4e",
  "created": "2026-12-13",
  "context": "Proposal: let a reviewer run a probe test with -v without a separate overlay.json write when the brief already lists overlay paths\nRole: reviewer\nRun: ork-20261213-050039-9766cbd4\nProject: slicer-go\nItem: S88\nEvidence: a single probe needed two Write calls (probe_test.go and overlay.json) before one go test run",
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
      "date": "2026-12-13",
      "event": "ask"
    }
  ]
}
---

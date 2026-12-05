---
{
  "id": 968,
  "title": "Tool feedback (feature, ork): Base overlays could flag a new test that passes in well under a millisecond while launchin",
  "status": "open",
  "key": "tool-feedback.ork-d69f0eab",
  "created": "2026-12-04",
  "context": "Proposal: Base overlays could flag a new test that passes in well under a millisecond while launching a fake subprocess, so the reviewer checks with -v that it ran\nRole: reviewer\nRun: ork-20261205-031633-2ef6c2b4\nProject: ork\nItem: S1218\nEvidence: TestClaudeRunnerKeepsTheExitTailOf* reported 0.005s for the package; -v confirmed both ran",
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
    "S1218"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    }
  ]
}
---

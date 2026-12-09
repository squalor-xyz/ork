---
{
  "id": 877,
  "title": "Tool feedback (feature, ork): when a diff adds output strings that no CLI fixture prints, list in the brief which unit t",
  "status": "decided",
  "key": "tool-feedback.ork-6d12d792",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: when a diff adds output strings that no CLI fixture prints, list in the brief which unit test asserts each string so the UI pass can find them directly\nRole: ui\nRun: ork-20261202-214957-37a1e8b8\nProject: ork\nItem: S851\nEvidence: brief section \"CLI render fixtures for the changed output\" listed \"Skipped:\", \"Output cut after\" and \"go test:\" as unrendered; I found them in internal/cli/apitests_test.go:74-111 and :216-238 by hand",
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
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file 872, drop 877 and 885",
  "refs": [
    "S851"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

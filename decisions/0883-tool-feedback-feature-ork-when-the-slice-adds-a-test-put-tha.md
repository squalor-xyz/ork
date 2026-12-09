---
{
  "id": 883,
  "title": "Tool feedback (feature, ork): when the slice adds a test, put that test's -run revert command first in Base overlays, ev",
  "status": "decided",
  "key": "tool-feedback.ork-87eb3844",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: when the slice adds a test, put that test's -run revert command first in Base overlays, even when there are more than 20 test lines\nRole: reviewer\nRun: ork-20261202-221633-da785f13\nProject: ork\nItem: S854\nEvidence: the new test TestBaseOverlayIntroNamesAFailureByItsFirstLines was not among the 20 listed Test lines (91 left out), so I had to build its command from the package line",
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
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file, as one combined base-overlay slice (recommended option)",
  "refs": [
    "S854"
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

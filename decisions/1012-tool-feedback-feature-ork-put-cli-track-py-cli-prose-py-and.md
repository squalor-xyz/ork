---
{
  "id": 1012,
  "title": "Tool feedback (feature, ork): put cli_track.py, cli_prose.py and errors.py in the python-ref bundle when a slice ports d",
  "status": "decided",
  "key": "tool-feedback.ork-99c4ed28",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: put cli_track.py, cli_prose.py and errors.py in the python-ref bundle when a slice ports dispatcher-wide behaviour, so `mutates` and the error-class hierarchy can be checked\nRole: reviewer\nRun: ork-20261206-044317-7562bd4a\nProject: slicer-go\nItem: S56\nEvidence: python-ref has no cli_track.py, cli_prose.py or errors.py, so config `mutates` and whether RenderError is a StateError could not be checked",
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
  "rationale": "Standing delegation (routine tool-feedback ask), session 75648398, 2026-12-05. Filed as S1420.",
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

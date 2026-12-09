---
{
  "id": 703,
  "title": "How does the TUI learn that the run-store read failed?",
  "status": "decided",
  "key": "ui.bell-baseline-read",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "A failed engine-run read looks empty, so the bell baseline is wrong and old runs ring.",
  "options": [
    {
      "label": "snapshot-error",
      "summary": "engine_runs_error (omitempty) on source.Snapshot and the daemon snapshot wire; a failed read neither rings nor takes a baseline"
    },
    {
      "label": "tui-guess",
      "summary": "baseline only once the engine run list is non-empty"
    },
    {
      "label": "leave",
      "summary": "document the old-runs ring; no change"
    }
  ],
  "recommendation": {
    "label": "snapshot-error",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "snapshot-error",
  "rationale": "Owner chose 'Snapshot error field' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S234"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

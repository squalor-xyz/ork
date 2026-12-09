---
{
  "id": 921,
  "title": "Does a slice that changes only brief or prompt text in internal/engine skip the UI pass (rule u10, S987)?",
  "status": "decided",
  "key": "ui.pass-brief-only-skip",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S987: S936 changed only internal/engine/brief.go, clifixtures.go and docs/design.md, but its Files named internal/cli/render_test.go (read only), so sliceTouchesUI started a ui-1 pass with no view to check.",
  "options": [
    {
      "label": "skip",
      "summary": "a slice whose diff changes only internal/engine files (brief or prompt text), with docs other than docs/dashboard.md and the run's tracking paths, is treated as not touching the UI and runs no UI pass"
    },
    {
      "label": "keep",
      "summary": "keep the Files-based u10 test as it is"
    }
  ],
  "recommendation": {
    "label": "skip",
    "reasoning": "No view changes, so the pass has nothing to judge."
  },
  "decision": "skip",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04: chose \"Skip UI pass for brief-only\": a slice that changes only brief or prompt text in internal/engine is tagged as not touching the UI and skips the UI pass.",
  "refs": [
    "S987"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

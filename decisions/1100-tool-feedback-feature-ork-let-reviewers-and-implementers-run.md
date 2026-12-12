---
{
  "id": 1100,
  "title": "Tool feedback (feature, ork): let reviewers and implementers run Python-backed parity with SLICER_PY_SRC set to the brie",
  "status": "decided",
  "key": "tool-feedback.ork-066cf295",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-09",
  "decided_at": "2026-12-12",
  "context": "Proposal: let reviewers and implementers run Python-backed parity with SLICER_PY_SRC set to the brief's allowed read path, without a DefaultPySrc overlay workaround\nRole: reviewer\nRun: ork-20261209-044352-d4e3d227\nProject: slicer-go\nItem: S39\nEvidence: env prefixes are denied, so both the implementer and I had to overlay harness.go with an absolute DefaultPySrc to run the slice's own Check 1",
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
  "decision": "duplicate of S1319",
  "rationale": "Jon approved filing ork open tool-feedback asks as slices except duplicates, session 2026-12-12: \"yes file them, if they're not already dupes\". Open S1319 covers the SLICER_PY_SRC reference path.",
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---

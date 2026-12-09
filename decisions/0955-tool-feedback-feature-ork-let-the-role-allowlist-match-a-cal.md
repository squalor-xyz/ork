---
{
  "id": 955,
  "title": "Tool feedback (feature, ork): Let the role allowlist match a call that is allowed apart from a trailing 2>&1 and single-",
  "status": "decided",
  "key": "tool-feedback.ork-8a404f42",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Proposal: Let the role allowlist match a call that is allowed apart from a trailing 2>&1 and single-quoted arguments, instead of raising a permission question\nFiled by: orchestrator\nSource: outside a run\nProject: slicer-go\nItem: \nEvidence: slicer edit S09 --section Check --text '...backticks...' --render --strict 2>&1 was flagged not covered by Bash(slicer *) in ork-20261204-232823-50699615; owner approved allowing these 2026-12-04",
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
    "reasoning": "Filed with ork feedback by orchestrator; code cannot judge its cost."
  },
  "decision": "file",
  "rationale": "Standing delegation (routine tool-feedback ask), session 1783f04d, 2026-12-04. Filed as S1225.",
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

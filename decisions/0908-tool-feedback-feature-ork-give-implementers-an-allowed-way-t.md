---
{
  "id": 908,
  "title": "Tool feedback (feature, ork): give implementers an allowed way to run a test package under the CI-like PATH of a Check l",
  "status": "decided",
  "key": "tool-feedback.ork-c4af6e5c",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: give implementers an allowed way to run a test package under the CI-like PATH of a Check line (for example an ork api command), so red can be seen without temporary init files\nRole: implementer\nRun: ork-20261203-170508-1777d4f6\nProject: ork\nItem: S967\nEvidence: S967 needs red under a reduced PATH, but the allowlist has no sh -c, env prefix or ln, so I emulated it with temporary zz_cipath_tmp_test.go init files",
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
  "rationale": "Standing delegation (session 1783f04d, 2026-12-03): take the recommendation on routine owner questions. Filed as S976.",
  "refs": [
    "S967"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

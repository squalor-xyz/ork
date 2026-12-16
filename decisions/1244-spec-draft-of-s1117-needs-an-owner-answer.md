---
{
  "id": 1244,
  "title": "Spec draft of S1117 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1117-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "S1487 already covers the reported case for Claude roles, so this slice probably needs no relay run. The sections above are written as verification only.\n\nQuestion: S1117 is already covered for Claude roles by S1487; what should happen to it?\nOptions:\n1. close-covered: retire S1117 as covered by S1487 (adj 1029), with no relay run\n2. verify-only: run S1117 as drafted, with no file changes, only the existing tests and project checks\n3. other-vendors: rewrite S1117 so Codex and Grok briefs also say whether cited paths outside the worktree may be read\nRecommend: 1 - the behavior and its tests exist, and a run with no changes adds nothing\nDecision key: tracking.s1117-covered",
  "decision": "Retire S1117 as covered by S1487 and S1593",
  "rationale": "Jon chose the recommended option in an interactive question, answered 2026-12-16",
  "refs": [
    "S1117"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

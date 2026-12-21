---
{
  "id": 1371,
  "title": "Spec draft of S1357 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1357-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Where does the duplicate-function check run, and how does it pick the canonical package?\nOptions:\n1. Reviewer and gate brief section: same place as `## Ported regexps`; the canonical package is the one the slice's Files or Implement text names as the target (for example `internal/pytext`).\n2. Spec-check lint: the check flags the duplicates while the spec is drafted, so the spec's own Check gets the grep before the slice runs.\n3. Both: the spec check suggests the grep and the brief section verifies after the diff.\nRecommend: 1 - it reuses the S1139 pattern and works from the diff, so it also catches copies the spec never named.\nDecision key: engine.dup-func-check",
  "decision": "1 reviewer and gate brief section",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1357"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

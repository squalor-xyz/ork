---
{
  "id": 1440,
  "title": "Spec draft of S1461 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1461-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Question: How should the spec check learn which role a spec adds to a brief condition, and for which sentence?\nThe S1456 spec said this only in prose, and named the existing roles in the same step as the added one.\nOptions:\n1. Marker line: Implement carries a line such as Brief role added: `RoleArchitect` \"You may copy a file\"; this also adds that rule to internal/roles/prompts/spec-draft.md and its golden.\n2. Infer from prose: take every role constant and double-quoted phrase in an Implement step that names BuildBrief; no prompt change, but existing roles are listed too and unquoted sentences are missed.\n3. Role only: list every false row for each role constant Implement names in any brief test, with no sentence filter; simplest, but noisy and broader than the slice title.\nRecommend: 1 - it is exact and follows the Edited symbols: and Deleted symbols: marker pattern.\nDecision key: speccheck.brief-role-trigger",
  "decision": "1 Marker line: Implement carries a Brief role added: line; the rule is added to internal/roles/prompts/spec-draft.md and its golden.",
  "rationale": "Routine; delegate took the recommendation. Exact, and it follows the Edited symbols: and Deleted symbols: marker pattern already in spec-draft.md.",
  "refs": [
    "S1461"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---

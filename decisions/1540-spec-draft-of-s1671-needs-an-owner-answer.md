---
{
  "id": 1540,
  "title": "Spec draft of S1671 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1671-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "The existing no-render warning skips pause text. The recommended option warns only, and only where a UI pass runs, so engine-only diffs stay uncovered (adj 921).\n\nQuestion: How should ork make sure new pause-reason text gets a render fixture?\nRoutine: yes\nOptions:\n1. Warn: extend the no-render-shows warning to pause text added in internal/engine (UI brief, gate brief, card); advisory, and only when a UI pass runs.\n2. Test: add a Go test that fails when a pause-reason function has no render fixture; it blocks and covers engine-only slices, but misses inline pause strings and needs an exemption list.\n3. Brief: add one sentence to the implementer brief asking for a fixture with each new pause text; smallest change, nothing checks it.\nRecommend: 1 - it reuses the S737 and S1831 pattern, catches inline strings and blocks no run.\nDecision key: ui.pause-reason-fixtures",
  "decision": "ui.pause-reason-fixtures: 1 - Warn",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1671 needs an owner answer",
  "refs": [
    "S1671"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---

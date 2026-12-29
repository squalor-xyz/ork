---
{
  "id": 1467,
  "title": "Spec draft of S1485 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1485-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: S1485 looks covered by existing reference handling; retire it or land a regression test?\nOptions:\n1. Retire as covered: no run; the refs dir (adj 959), the ref bundle (adj 1014) and the per-round cited copies (adj 1079, adj 1402) already answer the request.\n2. Test only: run the sections above to guard the fix-round behavior, with no behavior change.\n3. Handle stale note paths: also design how ork treats a slice note that names a copy in an earlier round's temp dir; this needs a new spec.\nRecommend: 1 - the code has no round-dependent step that drops the refs dir or keeps an old copy path in the brief, and adj 1278 and adj 1280 retired covered slices the same way.\nDecision key: roles.fix-round-reference",
  "decision": "Retire as covered: adj 959, 1014, 1079 and 1402 already answer the request",
  "rationale": "No round-dependent step drops the refs dir or keeps an old copy path in the brief (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S1485"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1349,
  "title": "Spec draft of S1301 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1301-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: S1301 duplicates S966, which landed the gate temp-dir grant. What should happen to it?\nOptions:\n1. Retire: retire S1301 as a duplicate of S966 (as S1347 and S1317 were), with the grant verified by the existing tests.\n2. Verify only: keep the slice as drafted above, run the three checks, then retire it.\n3. Probe a live gate: run a gate and attempt a `cp` into its temp dir to see whether a denial still happens. The spec would then need a real failing case first.\nRecommend: 1 - the runner, brief and tests already cover the gate, and every denial report predates S966.\nDecision key: roles.gate-temp-write-duplicate",
  "decision": "1 retire-duplicate",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule (2026-12-19: answer myself).",
  "refs": [
    "S1301"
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

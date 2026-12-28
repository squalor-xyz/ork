---
{
  "id": 1441,
  "title": "Spec draft of S1465 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1465-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "S1452, under Not in this slice, listed S1465 among the duplicates to retire once it landed. The 2026-12-20 note then folded S1451 and S1467 into S1465. The draft treats S1465 as still wanted for the one case S1452 leaves open.\n\nQuestion: What should ork do when a round changed files but none of the slice's Files paths?\nOptions:\n1. Return to implementer: same path as the S1452 empty round; two such rounds in a row pause for you.\n2. Pause at once: ask the owner the first time, because the Files list may be wrong.\n3. Return once, then review: the second such round goes on to check and review with the scope warning, so a wrong Files list cannot block a run.\n4. Retire S1465: keep adj 119 as warning only; S1452 already covers the reported case.\nRecommend: 1 - it reuses the S1452 behavior, and touching no listed path is a much stronger signal than the extra-file case that adj 119 made a warning.\nDecision key: engine.files-scope-none\n\nQuestion: Does S1465 also run the slice's rg Check lines before review (folded in from S1467)?\nOptions:\n1. Separate item: keep S1465 to the Files-path stop and file the rg rows on their own.\n2. Include here: also run the rg Check rows with the round check; the spec needs more steps and tests, and the size becomes M.\n3. Drop it: the gate already runs the slice's Check rows.\nRecommend: 1 - it is a second behavior that the title does not name, and today `runSliceChecks` is called from the gate and landing, not before review.\nDecision key: engine.round-check-rg-rows",
  "decision": "engine.files-scope-none: 1 Return to implementer, as the S1452 empty round does; two such rounds in a row pause. engine.round-check-rg-rows: 1 Separate item.",
  "rationale": "Routine; delegate took both recommendations. It reuses S1452's behavior, and the rg rows are a second behavior that the title does not name.",
  "refs": [
    "S1465"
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

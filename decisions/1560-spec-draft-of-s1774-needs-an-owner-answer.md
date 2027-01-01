---
{
  "id": 1560,
  "title": "Spec draft of S1774 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1774-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Which changed files get the \"New functions stubbed\" revert line?\nRoutine: yes\nOptions:\n1. Every file that adds a function: new and existing product files, skipping functions moved from another changed file of the package.\n2. Existing files only: a new file keeps just its plain revert, so tests of its functions still end in a build failure.\n3. Only when a test calls one: offer the line only when a test the slice added calls an added function of that file.\nRecommend: 1 - it covers the reported build failure wherever the function lives and needs no analysis of test calls, at the cost of one more go vet for each such file.\nDecision key: baseoverlay.added-func-stub",
  "decision": "baseoverlay.added-func-stub: 1 - Every file that adds a function",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1774 needs an owner answer",
  "refs": [
    "S1774"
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

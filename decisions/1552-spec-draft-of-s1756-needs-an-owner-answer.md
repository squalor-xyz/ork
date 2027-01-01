---
{
  "id": 1552,
  "title": "Spec draft of S1756 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1756-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: What does Base overlays offer when the product-only overlay cannot build?\nRoutine: yes\nOptions:\n1. Per-function reverts: one vetted overlay for each changed function, taking only its body from the base, capped at 20.\n2. Point to existing lines: say it cannot build and refer to the \"Base bodies, API kept\" and \"Wiring-only revert\" lines, with no new overlays.\n3. Note only: say it cannot build and tell the reviewer to revert one function by hand in the temp directory.\nRecommend: 1 - the title asks for a per-symbol mutation, and ork can build it deterministically where option 3 leaves hand work and option 2 reverts every body at once.\nDecision key: baseoverlay.product-only-sibling",
  "decision": "baseoverlay.product-only-sibling: 1 - Per-function reverts",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1756 needs an owner answer",
  "refs": [
    "S1756"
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

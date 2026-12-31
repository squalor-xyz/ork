---
{
  "id": 1541,
  "title": "Spec draft of S1676 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1676-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: When should the API-kept line be marked as unable to show red?\nRoutine: yes\nS1689 already names the new functions on the line. This slice adds a statement about the slice's own tests.\nOptions:\n1. Whole line only: mark it only when no test of the slice in the package reaches anything the line reverts.\n2. Per test too: also name each new-code-only test when other tests of the slice can still turn the line red.\nRecommend: 1 - it matches the slice title and adds text only when the line is useless for this slice.\nDecision key: baseoverlay.api-kept-no-red-scope",
  "decision": "baseoverlay.api-kept-no-red-scope: 1 - Whole line only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1676 needs an owner answer",
  "refs": [
    "S1676"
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

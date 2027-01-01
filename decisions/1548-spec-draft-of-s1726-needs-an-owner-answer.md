---
{
  "id": 1548,
  "title": "Spec draft of S1726 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1726-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should ork find the design.md paragraph that describes a changed function?\nRoutine: yes\nThe paragraph in the report (the automatic base-overlay pass run) cites no function, so citation matching finds it only once a citation is added. `overlayPackagePasses` has been touched by 8 commits, so matching by history would list several paragraphs for it.\nOptions:\n1. Citations only: list paragraphs that cite the changed function as (`path.go`, `Symbol`), and add the missing citation in this slice\n2. Citations and history: also list paragraphs whose lines came from commits that touched the function\nRecommend: 1 - it is precise, uses the existing adj 409 form and needs no history reads, though uncited paragraphs stay unlisted\nDecision key: review.design-paragraph-match",
  "decision": "review.design-paragraph-match: 1 - Citations only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1726 needs an owner answer",
  "refs": [
    "S1726"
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

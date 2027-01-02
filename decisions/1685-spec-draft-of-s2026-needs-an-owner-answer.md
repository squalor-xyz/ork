---
{
  "id": 1685,
  "title": "Spec draft of S2026 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2026-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: What should ork do with a Check row that is to run before any edit?\nRoutine: yes\nOptions:\n1. ork-runs-once: ork runs it once before the first implementer session, never again, and tells roles not to run it.\n2. implementer-only: ork never runs it; the implementer runs it before the first edit and is told not to rerun it.\n3. base-checkout: ork runs it in every batch in a temporary checkout of the base commit.\nRecommend: 1 - code takes the baseline on the unedited tree, with no temporary checkout and no reliance on a model's ordering.\nDecision key: checks.before-edit-run\n\nQuestion: How does a slice mark a Check row that runs before any edit?\nRoutine: yes\nOptions:\n1. leading-marker: the entry starts with `[BEFORE EDIT]`, then the command span.\n2. prose-phrase: ork reads the words \"before any edit\" anywhere in the entry.\nRecommend: 1 - it matches the `[AFTER LAND]` and `[HUMAN CHECK]` markers, and ordinary prose cannot trigger it.\nDecision key: checks.before-edit-marker",
  "decision": "checks.before-edit-run: 1 - ork-runs-once\nchecks.before-edit-marker: 1 - leading-marker",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2026 needs an owner answer",
  "refs": [
    "S2026"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1502,
  "title": "Spec draft of S1526 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1526-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Context for question 1: adj 463 (`cli.held-line`) chose a short held line that fits 80 columns over wrapping it. Naming every question's flag on one line would pass 80 columns for a mixed item.\n\nQuestion: What does the held line name when an item has a question with no key?\nRoutine: yes\nOptions:\n1. first-keyless: one line per item with the exact flag of its first keyless question; the listing above shows the other addresses\n2. per-question: one held line for each question, each with its exact flag\n3. all-flags: one wrapped line per item with every question's flag, which changes the no-wrap choice of adj 463\nRecommend: 1 - it matches the slice title, stays one short line and leaves keyed-only items unchanged\nDecision key: cli.held-line-keyless\n\nQuestion: Does the spec draft's unknown-key refusal list the accepted keys too?\nRoutine: yes\nOptions:\n1. both: `run`, `wave start` and `spec draft --answer` all list the accepted keys\n2. run-only: change only `run` and `wave start`, and leave the daemon's draft refusal as it is\nRecommend: 1 - it is the same missing hint on the same flag, for a few lines of code\nDecision key: cli.answer-unknown-key",
  "decision": "cli.held-line-keyless: 1 - first-keyless\ncli.answer-unknown-key: 1 - both",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1526 needs an owner answer",
  "refs": [
    "S1526"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

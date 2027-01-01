---
{
  "id": 1603,
  "title": "Spec draft of S1870 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1870-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which brief hash tests should a role prompt in Files list?\nRoutine: yes\nOptions:\n1. Any prompt: every test that calls BuildBrief and holds a hash is listed for any embedded prompt.\n2. Match the role: list a test only when the role and vendor it briefs can embed that prompt.\nRecommend: 1 - the list is advisory, and reading the role and vendor from test code through helpers and loops is fragile.\nDecision key: spec-check.pinned-prompt-match",
  "decision": "spec-check.pinned-prompt-match: 1 - Any prompt",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1870 needs an owner answer",
  "refs": [
    "S1870"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

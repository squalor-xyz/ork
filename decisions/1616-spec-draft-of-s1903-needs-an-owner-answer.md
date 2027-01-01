---
{
  "id": 1616,
  "title": "Spec draft of S1903 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1903-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How are added tests named under a product file once the shared 20-line cap is spent?\nRoutine: yes\nOptions:\n1. names-line: keep both caps; an entry whose added tests were cut gets one line with their names, no commands, saying one may pass with the file reverted.\n2. per-entry-cap: give each product file entry its own cap of 20 added-test lines with full commands, which allows up to 400 such lines in a brief.\nRecommend: 1 - it names every added test under every built entry and grows the brief by at most one line per entry.\nDecision key: brief.overlay-cut-tests",
  "decision": "brief.overlay-cut-tests: 1 - names-line",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1903 needs an owner answer",
  "refs": [
    "S1903"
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

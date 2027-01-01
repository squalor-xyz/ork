---
{
  "id": 1592,
  "title": "Spec draft of S1854 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1854-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should the UI brief learn of an implementer's render failure?\nRoutine: yes\nOptions:\n1. fixed-section: every UI brief that expects renders carries a short conditional section; ork reads no report text\n2. report-line: the implementer writes a new `Render failed: FIXTURE | ERROR` line, and ork adds a section naming each fixture only then\n3. text-match: ork searches implementer reports for sandbox error text about renders and adds the section on a match\nRecommend: 1 - smallest change, with no new report format and no fragile matching of free text\nDecision key: roles.ui-render-failures",
  "decision": "roles.ui-render-failures: 1 - fixed-section",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1854 needs an owner answer",
  "refs": [
    "S1854"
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

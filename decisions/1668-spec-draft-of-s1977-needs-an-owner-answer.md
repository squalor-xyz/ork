---
{
  "id": 1668,
  "title": "Spec draft of S1977 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1977-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: How should ork handle an allowed script Check line that the role's sandbox still refuses?\nRoutine: yes\nOptions:\n1. brief-mark: tell a Claude implementer, beside each `bash` or `sh` Check line ork also runs, to report a refusal as sandbox-limited and not retry; no permission change.\n2. measure-first: spend a vendor run to find why Claude refused an admitted script command, and change the slice to fix that cause.\n3. close: retire the slice, because the brief already says a denied check goes under item 6 and ork re-runs the checks, and AINAL, where it was seen, is parked.\nRecommend: 1 - It is the title's second choice, works whatever the cause of the refusal, and widens nothing.\nDecision key: brief.refused-script-check\n\nRelated open items, for context only (this draft does not cover them): S1992, S2113, S2118 and S2132 report that the absolute-path form of a script is denied while the relative form runs.",
  "decision": "brief.refused-script-check: 1 - brief-mark",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1977 needs an owner answer",
  "refs": [
    "S1977"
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

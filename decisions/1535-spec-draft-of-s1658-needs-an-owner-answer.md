---
{
  "id": 1535,
  "title": "Spec draft of S1658 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1658-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should ork recognise that an implementer report calls a [fix] already resolved?\nRoutine: yes\nOptions:\n1. phrases: match fixed phrases such as \"already resolved\" in the report item that names the cited path; no prompt change\n2. report-line: ask the implementer for an `Already resolved: PATH:LINE` line and read only that; a report that omits it is missed\n3. no-claim: flag every [fix] whose quoted text is still on the cited lines, whatever the report says; more false flags\nRecommend: 1 - it works on reports as they are written today and keeps false flags low\nDecision key: review.resolved-claim-detection\n\nQuestion: What should ork do when a claimed fix still has the quoted text on the cited lines?\nRoutine: yes\nOptions:\n1. brief-note: add an advisory section to the next reviewer and gate briefs\n2. send-back: return the slice to the implementer for another round before any review\n3. pause: pause the run and ask the owner\nRecommend: 1 - a text match can be wrong, so a reviewer should judge it, and it costs no extra round\nDecision key: review.resolved-claim-action",
  "decision": "review.resolved-claim-detection: 1 - phrases\nreview.resolved-claim-action: 1 - brief-note",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1658 needs an owner answer",
  "refs": [
    "S1658"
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

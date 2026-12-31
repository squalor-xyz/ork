---
{
  "id": 1527,
  "title": "Spec draft of S1628 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1628-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How does the spec check learn which constants and help strings a slice changes?\nRoutine: yes\nOptions:\n1. Existing markers: constants come from the Edited symbols line and old strings from the Removed phrases line, and the spec-draft prompt says both cover this case.\n2. Infer from prose: take the backticked and quoted spans of Implement that match an exported constant or a current string literal, with no prompt change.\n3. New markers: add separate lines for changed constants and changed help strings, with new prompt text for each.\nRecommend: 1 - it follows the marker lines already decided (adj 1374, 1388, 1396) and adds no new syntax, though a spec that omits the lines gets no list.\nDecision key: speccheck.outside-tests-source",
  "decision": "speccheck.outside-tests-source: 1 - Existing markers",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1628 needs an owner answer",
  "refs": [
    "S1628"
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

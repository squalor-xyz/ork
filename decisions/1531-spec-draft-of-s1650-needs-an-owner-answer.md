---
{
  "id": 1531,
  "title": "Spec draft of S1650 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1650-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How should the spec check catch a parser whose input ork cuts before writing it?\nRoutine: yes\nOptions:\n1. prompt-rule: add one bullet to the spec check prompt, and the role reads the writer and compares its cut with the input size\n2. brief-section: ork code adds a spec check brief section that lists its log cuts and limits when a slice names a check log parser\n3. close: build nothing, because S1516 already keeps the slicer check JSON whole\nRecommend: 1 - telling whether a step parses cut text needs judgment, and the rule also covers cuts in other projects\nDecision key: spec-check.cut-inputs",
  "decision": "spec-check.cut-inputs: 1 - prompt-rule",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1650 needs an owner answer",
  "refs": [
    "S1650"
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

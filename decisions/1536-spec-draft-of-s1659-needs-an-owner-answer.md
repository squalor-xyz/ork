---
{
  "id": 1536,
  "title": "Spec draft of S1659 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1659-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How does ork learn that a slice adds a new source to a field's value?\nRoutine: yes\nOptions:\n1. Marker line: Implement names the field on a `Widened fields:` line and ork lists its fixed-label print lines, like `Edited symbols:`.\n2. Every named field: ork lists print lines for every backticked Type.Field in Implement, with no new line but more noise, and it misses steps that name no field.\n3. Prompt rule only: the spec-draft and spec-check prompts tell the role to look for fixed labels, with no code check.\nRecommend: 1 - it is deterministic and follows adj 1388, though it depends on the drafter writing the line.\nDecision key: spec-check.widened-field-trigger",
  "decision": "spec-check.widened-field-trigger: 1 - Marker line",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1659 needs an owner answer",
  "refs": [
    "S1659"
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

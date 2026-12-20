---
{
  "id": 1337,
  "title": "Spec draft of S1296 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1296-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How should ork handle a listed harness that cannot reach the new call?\nOptions:\n1. Advice only: the text under the list tells the spec check to confirm reachability before writing a Finding, and no line is dropped.\n2. Advice and filter: also drop lines for harnesses that a static rule judges unable to reach the call, such as no go.mod, which can hide a real break.\n3. Retire S1296: S1254 already removed the reported go test case, and S1460 and S1471 cover narrowing the list.\nRecommend: 1 - whether a test reaches a call that is not written yet cannot be reliably decided from the source, and advice never hides a real line.\nDecision key: spec.reply-sequence-reach",
  "decision": "1 Advice only",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1296"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

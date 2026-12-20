---
{
  "id": 1331,
  "title": "Spec draft of S1287 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1287-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "The Implement and Failing tests text above is deliberately neutral until this is answered. With option 1, close S1287 instead of running it. With option 2 or 3, the spec needs a redraft.\n\nQuestion: What should S1287 do now that S1254 already removes the reported S949 lines?\nOptions:\n1. close as covered: no code change; reopen only if a non-go-test case shows the same noise.\n2. advice wording: keep the list as is, and change its closing advice to ask for a Finding only when the listed test reaches the branch the slice changes.\n3. reach filter: list a route only when a test using it also names a symbol that Implement names; this is a heuristic that cannot see branches and can hide real shifts.\nRecommend: 1 - the reported evidence no longer reproduces by reading the code, and no second case is recorded in this slice.\nDecision key: spec.reply-sequence-reach",
  "decision": "close: retire the slice as a duplicate of finished work.",
  "rationale": "Jon chose 'Close both (Recommended)'.",
  "refs": [
    "S1287",
    "S1254"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

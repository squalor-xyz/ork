---
{
  "id": 1476,
  "title": "Which model reviews size S slices?",
  "status": "decided",
  "key": "roles.reviewer-size-s",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat, ork orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "The Opus reviewer is one of the largest Claude costs, and the Codex plan is used only for the gate. Trial, not a permanent change.",
  "decision": "Trial over about 10 slices: Codex gpt-6.1-sol medium reviews size S slices, with Claude opus medium as backup. Claude runs the final gate on size S, so the review and the gate are not both Codex. Compare what it catches with Opus, then keep or drop it",
  "rationale": "Jon, 2026-12-30, in chat, answered 'yes' to: Should Codex take over reviews of size S slices, with Opus as backup and a Claude gate? I recommend yes, for about 10 slices, comparing what it catches with Opus.",
  "narrowed_by": [
    {
      "id": 1484,
      "scope": "the Codex reviewer is gpt-6.2-sol medium and the Claude gate for size S is sonnet low, with opus low as backup"
    }
  ],
  "refs": [
    "S2170"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1484: the Codex reviewer is gpt-6.2-sol medium and the Claude gate for size S is sonnet low, with opus low as backup"
    }
  ]
}
---

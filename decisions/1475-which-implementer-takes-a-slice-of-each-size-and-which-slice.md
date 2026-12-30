---
{
  "id": 1475,
  "title": "Which implementer takes a slice of each size, and which slices are slivered?",
  "status": "decided",
  "key": "roles.size-routing",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat, ork orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Since adj 1434 ork gives every size M slice whole to haiku, because the local rows are dropped before the carve is planned.",
  "decision": "S: Glimmer, whole or optionally slivered to reduce complexity. M: always slivered, slivers to Glimmer. For both, haiku is the cloud backup for the same small pieces. L: sonnet with opus as backup, plus an experiment that slivers L slices for Glimmer. The counted size M trial (adj 1458) is outside this rule",
  "rationale": "Jon, 2026-12-30, in chat: 'M slices should be split/slivered and given to the local glimmer. S slices, route through Glimmer, and optionally get slivered, esp to reduce complexity. haiku is the backup cloud model for that exact same situation', and 'for L slices, I'd like you to experiment with slivering those down to several small slices, and see how the local model handles those. but generally sonnet with opus backup would be good there.'",
  "narrows": [
    1434,
    1172,
    1087,
    1458
  ],
  "refs": [
    "S1925",
    "S2211"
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
      "note": "narrows 1434"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "narrows 1172"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "narrows 1087"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "narrows 1458"
    }
  ]
}
---

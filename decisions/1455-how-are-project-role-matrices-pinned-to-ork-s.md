---
{
  "id": 1455,
  "title": "How are project role matrices pinned to ork's?",
  "status": "decided",
  "key": "matrix.pin",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Four questions put to Jon on 2026-12-29: source, mechanism, default, local edits. Follows adj 535-540 (one-off copy) and Jon's 'everything should default to the ork default role matrix, unless specified otherwise'.",
  "decision": "Source: the registered project ork's own matrix, no separate master (adj 24 stands). Mechanism: ork syncs, copying and committing changes at the start of an autopilot pass and before a launch. Default: every registered project is pinned unless unpinned. Local edits: ork does not overwrite them; it reports the project as drifted until the owner unpins or re-syncs it.",
  "rationale": "Jon, 2026-12-29, picked: 'The ork project's own', 'ork syncs it', 'All, with opt-out', 'Stop and tell me' (all recommended).",
  "refs": [
    "S2210",
    "S261"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

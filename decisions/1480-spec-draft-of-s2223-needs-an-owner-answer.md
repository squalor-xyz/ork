---
{
  "id": 1480,
  "title": "Spec draft of S2223 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2223-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "The slice is recorded as size S; this draft judges it size M (two packages and several behaviours).\n\nAs the code stands, a size M carve that returns an effort 2 sliver files nothing and holds the slice until its spec changes or a cloud implementer is picked by hand. Once the matrix drives the carve, this can happen to any effort 2 M slice, including under autopilot. The draft adds no step for it.\n\nQuestion: What happens to a matrix-carved size M slice when the carve returns an effort 2 sliver?\nOptions:\n1. Whole on cloud: the slice is not carved, runs whole on haiku, and the plan note says why; an owner's local override is still held as today.\n2. Hold: keep today's finding and wait for a spec edit or a cloud implementer chosen by hand.\nRecommend: 1 - rule u6 says whole-slice rows apply when slivering is impossible, and autopilot would not stall.\nDecision key: roles.carve-effort-two",
  "decision": "roles.carve-effort-two: 1 - Whole on cloud",
  "rationale": "Already decided in adj 1478 (run whole); closes the duplicate draft question.",
  "refs": [
    "S2223"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

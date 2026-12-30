---
{
  "id": 1479,
  "title": "Should a spec-ahead check carve a size M slice and file its slivers?",
  "status": "decided",
  "key": "launch.carve-spec-ahead",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "options": [
    {
      "label": "carve-at-launch",
      "summary": "a spec-ahead check does not carve; the check made for a launch or an autopilot pass does"
    },
    {
      "label": "carve-ahead",
      "summary": "spec-ahead carves and files too, so the launch is ready sooner"
    }
  ],
  "recommendation": {
    "label": "carve-at-launch",
    "reasoning": "slivers filed early go stale when the spec changes and are not carved again"
  },
  "decision": "carve-at-launch",
  "rationale": "Slivers filed early go stale when the spec changes and are not carved again (routine recommendation taken under Jon's standing delegation; session 2026-12-30)",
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

---
{
  "id": 1477,
  "title": "What should a size M carve that fails for another reason do?",
  "status": "decided",
  "key": "launch.carve-failure",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "options": [
    {
      "label": "keep",
      "summary": "the spec check fails and is run again, as today"
    },
    {
      "label": "hold-item",
      "summary": "only that slice is held with the error as a finding, and the other items go on"
    },
    {
      "label": "run-whole",
      "summary": "that slice runs whole on its cloud rows, with the reason in the plan note"
    }
  ],
  "recommendation": {
    "label": "hold-item",
    "reasoning": "one bad carve should not stop other slices, and it still shows the failure"
  },
  "decision": "hold-item",
  "rationale": "One bad carve must not stop other slices, and the failure stays visible (routine recommendation taken under Jon's standing delegation; session 2026-12-30)",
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

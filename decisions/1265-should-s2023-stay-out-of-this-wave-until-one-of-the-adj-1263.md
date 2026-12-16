---
{
  "id": 1265,
  "title": "Should S2023 stay out of this wave until one of the adj 1263 triggers is recorded?",
  "status": "decided",
  "key": "autopilot.s2023-q1",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: Should S2023 stay out of this wave until one of the adj 1263 triggers is recorded?\nOptions:\n1. hold: do not start it now; start or close it only once a slicer note names 20 counted clean CI runs (first and last ids) or the crashed run id, so the implementer needs no CI access\n2. diagnose now: supersede adj 1263 and apply the recurrence steps (`-v` and GOTRACEBACK=crash) without waiting for a crash\nRecommend: 1 - adj 1263 says no run starts yet, and the slice records neither trigger",
  "options": [
    {
      "label": "hold",
      "summary": "do not start it now; start or close it only once a slicer note names 20 counted clean CI runs (first and last ids) or the crashed run id, so the implementer needs no CI access"
    },
    {
      "label": "diagnose now",
      "summary": "supersede adj 1263 and apply the recurrence steps (`-v` and GOTRACEBACK=crash) without waiting for a crash"
    }
  ],
  "recommendation": {
    "label": "hold",
    "reasoning": "adj 1263 says no run starts yet, and the slice records neither trigger"
  },
  "decision": "Option 1, hold: do not start S2023 until a slicer note names 20 counted clean CI runs or the crashed run id.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16); it repeats adj 1263.",
  "refs": [
    "S2023"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

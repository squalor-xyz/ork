---
{
  "id": 1488,
  "title": "How does the spec check avoid carving a slice that the local size trial should take whole?",
  "status": "decided",
  "key": "launch.carve-trial",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "options": [
    {
      "label": "skip-trial-slices",
      "summary": "no matrix carve for a slice the trial would take if it were well specified; the plan note names the trial"
    },
    {
      "label": "send-well-specified",
      "summary": "the spec check request carries well_specified for each item"
    },
    {
      "label": "carve-over-trial",
      "summary": "the spec check carves trial-size M slices"
    }
  ],
  "recommendation": {
    "label": "skip-trial-slices",
    "reasoning": "keeps a trial whole with no wire change"
  },
  "decision": "skip-trial-slices",
  "rationale": "Keeps a trial whole with no wire change; no trial is active now (routine recommendation taken under Jon's standing delegation; session 2026-12-30)",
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

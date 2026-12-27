---
{
  "id": 1413,
  "title": "May Glimmer take slices larger than size S?",
  "status": "decided",
  "key": "roles.local-model.size-widen",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply relayed from the agents-repo session, ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Every Glimmer trial so far (T28, T29, T35) used size S slices: S1563, S1941, S1327, S1307, S1551, S1607.",
  "options": [
    {
      "label": "evidence-only",
      "summary": "only sizes with recorded passing results; no evidence, no row"
    },
    {
      "label": "widen-now",
      "summary": "add size M rows now"
    }
  ],
  "recommendation": {
    "label": "evidence-only",
    "reasoning": "Owner direction"
  },
  "decision": "evidence-only",
  "rationale": "Jon 2026-12-27: 'maybe larger slices, if we have evidence for it performance-wise?' and 'No evidence, no row.' All trials were size S, so r40 stays size S.",
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---

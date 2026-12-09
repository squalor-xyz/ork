---
{
  "id": 706,
  "title": "F35: should ork retry leave the recorded vendor session when the lineup's first vendor is back?",
  "status": "decided",
  "key": "retry.vendor-after-fallback",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Retry resumes the sticky row and session (adj 214-216, 244).",
  "options": [
    {
      "label": "restart-chain-flag",
      "summary": "ork retry RUN --restart-chain restarts the role's chain at its first row, like a rounds retry; plain retry unchanged"
    },
    {
      "label": "keep",
      "summary": "retry resumes the sticky row; document stop and rerun"
    },
    {
      "label": "automatic",
      "summary": "every retry restarts at the first row whose vendor is not out"
    }
  ],
  "recommendation": {
    "label": "restart-chain-flag",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "restart-chain-flag",
  "rationale": "Owner chose '--restart-chain flag' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S252"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

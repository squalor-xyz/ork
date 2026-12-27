---
{
  "id": 1344,
  "title": "Which local models are trialled?",
  "status": "superseded",
  "key": "roles.local-model.served-model",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "options": [
    {
      "label": "qwen-vs-glimmer",
      "summary": "A/B qwen3.6-35b-a3b (fixing the stall cause) against dense Muse Glimmer 1.5 on vllm-metal 0.33+, no drafter and no new serving stack"
    },
    {
      "label": "qwen-only",
      "summary": "stay on qwen3.6-35b-a3b"
    }
  ],
  "recommendation": {
    "label": "qwen-vs-glimmer"
  },
  "decision": "qwen-vs-glimmer",
  "rationale": "Jon chose this option in an AskUserQuestion batch on the local-concurrency brief (docs/review-2026-12-20-local-concurrency.md).",
  "superseded_by": 1404,
  "refs": [
    "S2137"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    },
    {
      "date": "2026-12-27",
      "event": "supersede",
      "note": "by 1404"
    }
  ]
}
---

---
{
  "id": 1090,
  "title": "What shape does the owner session in ork take?",
  "status": "decided",
  "key": "owner-session.shape",
  "tags": [
    "owner-session"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, 2026-12-08",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Moving the chat into ork saves nothing alone; savings come from deterministic work in code and small per-request context.",
  "options": [
    {
      "label": "per-request",
      "summary": "A pane where each request starts a fresh bounded session seeded with an ork snapshot"
    },
    {
      "label": "persistent",
      "summary": "One persistent chat session ork hosts, with resume and restart"
    },
    {
      "label": "no-model",
      "summary": "More ork commands and keys, no model session"
    }
  ],
  "recommendation": {
    "label": "per-request",
    "reasoning": "Keeps per-turn context small instead of a growing 245k context."
  },
  "decision": "per-request",
  "rationale": "Jon, Claude Code session in the main checkout, 2026-12-08, chat reply '1a, 2 yes, 3a, 4a' (1a).",
  "refs": [
    "adj 1089"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

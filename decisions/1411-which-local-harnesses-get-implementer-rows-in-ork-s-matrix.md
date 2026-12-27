---
{
  "id": 1411,
  "title": "Which local harnesses get implementer rows in ork's matrix?",
  "status": "decided",
  "key": "roles.local-model.harness-rows",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply relayed from the agents-repo session, ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Follows adj 1404, 1405 and the 2026-12-27 llmnode upgrade (Splash, grok-local-run).",
  "options": [
    {
      "label": "all-suited",
      "summary": "every *-local harness gets rows where it is best suited"
    },
    {
      "label": "claude-local-only",
      "summary": "keep only claude-local rows"
    }
  ],
  "recommendation": {
    "label": "all-suited",
    "reasoning": "Owner direction"
  },
  "decision": "all-suited",
  "rationale": "Jon 2026-12-27: 'have all of the *-local 's in there, wherever appropriate/best-suited'. Applied: codex-local qwen4-35b-a3b rows r52-r54 (T28, T29). grok-local-run gets no row yet: ork has no adapter for it (matrixAdapters knows grok-local only).",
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

---
{
  "id": 994,
  "title": "What form should ork's outer-orchestrator guidance take?",
  "status": "decided",
  "key": "orchestrator.skill-form",
  "tags": [
    "orchestrator"
  ],
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "chat reply, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1355 designs guidance for an AI agent session that drives ork from outside (wave ticks, landing, findings, asks, spec-ahead, local-run watching). Jon added on 2026-12-05 'Or a hook if that's better'.",
  "options": [
    {
      "label": "skill",
      "summary": "A skill the agent reads, extending ork ai skill (S233)",
      "tradeoffs": "works in any vendor session; advice only, can be skipped"
    },
    {
      "label": "hooks",
      "summary": "Claude Code hooks shipped by ork that enforce the rules",
      "tradeoffs": "enforces; Claude Code only, not codex or grok"
    },
    {
      "label": "both",
      "summary": "A skill that states the rules plus hooks that enforce the ones that matter most",
      "tradeoffs": "enforcement where it matters, guidance everywhere; two things to keep in step"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "The costly mistakes in session 1783f04d (S1280 reconfirm, S1326 duplicate filing) skipped guidance the session already had; hooks enforce, the skill keeps other vendors covered."
  },
  "decision": "both",
  "rationale": "Jon, 2026-12-05 ~12:30 ET, replying to the skill/hooks/both options for S1355: 'I like c too' (c = both).",
  "refs": [
    "S1355"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

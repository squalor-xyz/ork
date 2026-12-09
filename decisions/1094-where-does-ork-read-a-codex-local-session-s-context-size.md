---
{
  "id": 1094,
  "title": "Where does ork read a codex-local session's context size?",
  "status": "decided",
  "key": "roles.codex-local-context-source",
  "asked_by": "orchestrator",
  "decided_by": "Jon",
  "recorded_by": "orchestrator",
  "via": "interactive question, orchestrator session 4df8d0a2, 2026-12-08",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "options": [
    {
      "label": "est",
      "summary": "estimate_streamed_bytes"
    },
    {
      "label": "probe",
      "summary": "probe_codex_config"
    },
    {
      "label": "between-rounds",
      "summary": "judge_turn.completed_total_after_each_round"
    }
  ],
  "recommendation": {
    "label": "between-rounds",
    "reasoning": "Jon chose judge between rounds, 2026-12-08: uses only data codex gives; a probe slice may follow."
  },
  "decision": "between-rounds",
  "rationale": "Jon chose judge between rounds, 2026-12-08: uses only data codex gives; a probe slice may follow.",
  "refs": [
    "S1631"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---

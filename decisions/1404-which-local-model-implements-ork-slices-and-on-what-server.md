---
{
  "id": 1404,
  "title": "Which local model implements ork slices, and on what server?",
  "status": "decided",
  "key": "roles.local-model.served-model-omlx",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "chat reply, Claude Code session on the Studio, 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "The Studio moved from vllm-metal to oMLX on 2026-12-27, which serves several models at once. adj 1344 ruled out a new serving stack. Evidence: agents repo, llmnode/local-model-setup.md and llmnode/verification.md (T28, T29).",
  "options": [
    {
      "label": "glimmer-claude-local",
      "summary": "Muse Glimmer 1.5 (glimmer15) through claude-local on oMLX implements small slices"
    },
    {
      "label": "keep-1344",
      "summary": "keep the qwen-vs-glimmer trial on vllm-metal with no new serving stack"
    }
  ],
  "recommendation": {
    "label": "glimmer-claude-local",
    "reasoning": "On six landed size-S slices glimmer15 through claude-local passed 12 of 12 runs in 70-166 s; full relays reached approval 4 of 4. Small, easy slices only; larger ones untested."
  },
  "decision": "glimmer-claude-local",
  "rationale": "Asked whether ork should use Glimmer through claude-local as an implementer for small slices, replacing adj 1344, Jon answered '1. Yes.' (2026-12-27). adj 1343's pause of codex-local and rule u14 (local implements only) were not part of the question and stand.",
  "supersedes": [
    1344
  ],
  "refs": [
    "S2137"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    },
    {
      "date": "2026-12-27",
      "event": "supersede",
      "note": "supersedes 1344"
    }
  ]
}
---

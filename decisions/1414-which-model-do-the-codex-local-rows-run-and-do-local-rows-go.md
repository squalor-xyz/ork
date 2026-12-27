---
{
  "id": 1414,
  "title": "Which model do the codex-local rows run, and do local rows go first for slivers and split parts?",
  "status": "decided",
  "key": "roles.local-model.default-and-order",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, ork orchestrator session 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Follows adj 1411-1413.",
  "options": [
    {
      "label": "glimmer-local-first",
      "summary": "glimmer15 on both claude-local and codex-local; local rows first for slivers, split parts and well-specified size S"
    },
    {
      "label": "qwen4-haiku-first",
      "summary": "codex-local on qwen4, haiku ahead of local for pieces"
    }
  ],
  "recommendation": {
    "label": "glimmer-local-first",
    "reasoning": "Owner direction"
  },
  "decision": "glimmer-local-first",
  "rationale": "Jon 2026-12-27: 'local should default to glimmer on codex and claude' and 'we really would like to push as much as possible to local implementers'. r52-r54 now glimmer15; r41/r53 ahead of r8, r43/r54 ahead of r4. Also: 'codex-local can come back' (ork vendor back codex-local).",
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

---
{
  "id": 1077,
  "title": "Where should the file-mutating mutation command live",
  "status": "decided",
  "key": "roles.mutate-command",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "adj 816 allows ork api * as read-only",
  "options": [
    {
      "label": "api",
      "summary": "ork api mutate with overlay"
    },
    {
      "label": "separate",
      "summary": "Separate ork mutate with own allowlist entry"
    },
    {
      "label": "table",
      "summary": "Build on mutationoverlay.go"
    }
  ],
  "recommendation": {
    "label": "api"
  },
  "decision": "separate",
  "rationale": "Jon, ork session 2026-12-08: 'Separate ork mutate'",
  "refs": [
    "S1595"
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

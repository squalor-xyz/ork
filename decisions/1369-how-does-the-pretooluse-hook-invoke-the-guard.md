---
{
  "id": 1369,
  "title": "How does the PreToolUse hook invoke the guard?",
  "status": "decided",
  "key": "orchestrator.guard-command",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Raised by ork spec draft S1355 on 2026-12-20.",
  "options": [
    {
      "label": "hook-flag",
      "summary": "ork ai hook --guard reads the payload on stdin; --install registers it"
    },
    {
      "label": "own-subcommand",
      "summary": "ork ai guard reads stdin"
    },
    {
      "label": "under-wave",
      "summary": "ork wave guard reads stdin"
    }
  ],
  "recommendation": {
    "label": "hook-flag"
  },
  "decision": "hook-flag",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1355"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 704,
  "title": "Which quote style and scope for command hints in CLI messages?",
  "status": "decided",
  "key": "cli.command-hint-quotes",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "CLI hints mix backticks, single quotes and bare commands (S158, S242).",
  "options": [
    {
      "label": "backticks-cli",
      "summary": "backticks on every command hint in internal/cli; daemon, engine and source messages stay bare; replaces S158/S242 bare wording"
    },
    {
      "label": "backticks-all",
      "summary": "backticks in cli, daemon, engine and source hints"
    },
    {
      "label": "bare-cli",
      "summary": "strip backticks and quotes in internal/cli"
    }
  ],
  "recommendation": {
    "label": "backticks-cli",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "backticks-cli",
  "rationale": "Owner chose 'Backticks, cli only' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S234"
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

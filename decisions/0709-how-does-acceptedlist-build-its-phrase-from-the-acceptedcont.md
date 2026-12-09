---
{
  "id": 709,
  "title": "How does acceptedList build its phrase from the acceptedContracts hook?",
  "status": "decided",
  "key": "cli.accepted-list-hook",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "acceptedList ignores the acceptedContracts test hook.",
  "options": [
    {
      "label": "export-formatter",
      "summary": "add roles.ContractsPhrase(versions []int); AcceptedContractsPhrase and acceptedList call it"
    },
    {
      "label": "copy-cli",
      "summary": "private phrase in internal/cli/upgrade.go"
    },
    {
      "label": "replace-hook",
      "summary": "make acceptedList an overridable variable"
    }
  ],
  "recommendation": {
    "label": "export-formatter",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "export-formatter",
  "rationale": "Owner chose 'Export formatter' in an interactive question, relay session 8d711f67, 2026-11-29.",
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

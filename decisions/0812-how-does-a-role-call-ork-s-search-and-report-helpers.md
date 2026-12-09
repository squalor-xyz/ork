---
{
  "id": 812,
  "title": "How does a role call ork's search and report helpers?",
  "status": "decided",
  "key": "roles.helper-surface",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Local roles waste turns on denied whole-file Reads; Jon asked for an ork API.",
  "options": [
    {
      "label": "1",
      "summary": "The ork API: ork api NAME ARGS, called through Bash(ork api *), text out and --json"
    },
    {
      "label": "2",
      "summary": "JSON input on the command line"
    },
    {
      "label": "3",
      "summary": "Plain subcommands such as ork outline"
    },
    {
      "label": "4",
      "summary": "An MCP stdio tool"
    },
    {
      "label": "5",
      "summary": "Hook-served outline in the denial text"
    }
  ],
  "recommendation": {
    "label": "1",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "1",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S811"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

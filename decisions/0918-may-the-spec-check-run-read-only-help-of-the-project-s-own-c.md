---
{
  "id": 918,
  "title": "May the spec check run read-only --help of the project's own CLI?",
  "status": "decided",
  "key": "roles.spec-check-cli-help",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S1086 and S1090: a slicer-project spec check was denied 'env PYTHONPATH=... python3 -m slicer changelog add --help' and read cli_parser.py instead. The read-only list admits only Bash(slicer * --help).",
  "options": [
    {
      "label": "allow",
      "summary": "the spec check may run the project's own CLI with --help as the last word"
    },
    {
      "label": "leave",
      "summary": "keep reading the parser source"
    }
  ],
  "recommendation": {
    "label": "allow",
    "reasoning": "Help output only reads."
  },
  "decision": "allow",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04, approving all four permission widenings: \"slicer implementer: ork api, Reviewer: python unittest, Spec check: CLI --help, Reviewer/gate: git check-ignore\".",
  "refs": [
    "S1086"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

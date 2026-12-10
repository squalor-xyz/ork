---
{
  "id": 1117,
  "title": "Test cut depth beyond the S1699 conservative pass",
  "status": "decided",
  "key": "tests.audit-depth",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "options": [
    {
      "label": "per-file",
      "summary": "Add a per-file pass over the largest test files"
    },
    {
      "label": "stop",
      "summary": "The conservative pass (S1701-S1706) is enough"
    }
  ],
  "recommendation": {
    "label": "per-file",
    "reasoning": "the conservative pass cuts about 2 percent"
  },
  "decision": "per-file",
  "rationale": "Claude Code session 2026-12-10, AskUserQuestion on the S1699 audit; Jon chose 'Add per-file pass': keep S1701-S1706 and spec second-pass children for the top 8-10 test files by lines, starting with daemon/runs_test.go and engine/brief_test.go.",
  "refs": [
    "S1699"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---

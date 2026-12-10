---
{
  "id": 1116,
  "title": "Test suite: what a test must earn to stay",
  "status": "decided",
  "key": "tests.keep-rule",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "Suite is ~210K test lines vs 96K code.",
  "options": [
    {
      "label": "keep-rule",
      "summary": "keep a test only if it definitively guards against breakage or bad behavior not already verified at a lower or higher level; AGENTS.md and the reviewer prompt enforce it"
    },
    {
      "label": "no-rule",
      "summary": "no standing rule"
    }
  ],
  "recommendation": {
    "label": "keep-rule"
  },
  "decision": "keep-rule",
  "rationale": "Jon, Claude Code session 2026-12-10: \"simplify the test suite ... keep anything that definitively prevents breakage or bad behavior but strip out anything that is questionable or is already verified at a lower or higher level (this should go for any project)\"; AskUserQuestion: audit then per-package; AGENTS.md rule + reviewer",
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

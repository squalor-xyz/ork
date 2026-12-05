---
{
  "id": 976,
  "title": "How should dashboard JavaScript get a syntax check?",
  "status": "open",
  "key": "review.js-syntax-check",
  "asked_by": "claude",
  "created": "2026-12-05",
  "options": [
    {
      "label": "go-test-node",
      "summary": "Go test runs node --check, skips without node"
    },
    {
      "label": "allowlist-node",
      "summary": "add node --check to the reviewer allowlist"
    },
    {
      "label": "none",
      "summary": "no check"
    }
  ],
  "recommendation": {
    "label": "go-test-node",
    "reasoning": "node is not on PATH on this host, so either option needs node installed; both add a tool."
  },
  "refs": [
    "S1283"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

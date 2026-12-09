---
{
  "id": 976,
  "title": "How should dashboard JavaScript get a syntax check?",
  "status": "decided",
  "key": "review.js-syntax-check",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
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
  "decision": "go-test-node",
  "rationale": "Jon chose 'go-test-node' for adj 976 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1283"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

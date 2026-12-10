---
{
  "id": 1118,
  "title": "Prompt phrase tests in internal/roles",
  "status": "decided",
  "key": "tests.prompt-golden",
  "decided_by": "Jon Robbins",
  "via": "Claude Code session",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "options": [
    {
      "label": "golden",
      "summary": "One golden per prompt file; cut the 64 phrase tests"
    },
    {
      "label": "keep",
      "summary": "Keep the phrase tests"
    }
  ],
  "recommendation": {
    "label": "keep",
    "reasoning": "phrase tests name intent"
  },
  "decision": "golden",
  "rationale": "Claude Code session 2026-12-10, AskUserQuestion on the S1699 audit; Jon chose 'Replace with a golden': one golden per prompt file pins the whole text and the 64 phrase tests are cut.",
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

---
{
  "id": 725,
  "title": "Should S672's check also refuse to launch a claude-local run whose argv holds an Edit or Write rule that is not in the hook allowlist?",
  "status": "decided",
  "key": "roles.claude-local-hook-rules-check",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Edit/Write rules in --allowedTools drifted from the claude-local approval hook allowlist.",
  "options": [
    {
      "label": "test-only",
      "summary": "a go test over every claude-local role shape; nothing changes at launch"
    },
    {
      "label": "launch-guard",
      "summary": "also refuse the launch in claudeRunner.Run"
    }
  ],
  "recommendation": {
    "label": "test-only",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "test-only",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S672"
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

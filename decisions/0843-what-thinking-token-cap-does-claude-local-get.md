---
{
  "id": 843,
  "title": "What thinking-token cap does claude-local get?",
  "status": "decided",
  "key": "roles.local-thinking-cap",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S841 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "budget-8192",
      "summary": "budget-8192: claude-local only, in claudeEnv, the environment variable the launcher documents for a thinking-token budget, set to 8192. The implementer reads the launcher help and uses that name. If the help lists no such variable, the implementer stops. Cloud Claude is unchanged."
    },
    {
      "label": "budget-4096",
      "summary": "budget-4096: the same mechanism with 4096."
    },
    {
      "label": "no-cap",
      "summary": "no-cap: leave thinking uncapped. This slice only ends the unchanged-stat implementer round."
    }
  ],
  "recommendation": {
    "label": "budget-8192",
    "reasoning": "a launcher budget keeps reasoning on, under the 70,000-token fresh-session limit, and stops the slice if the launcher has no such variable."
  },
  "decision": "budget-8192",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Cap thinking, retry once (Recommended)'; chose the recommended cap.",
  "refs": [
    "S841"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

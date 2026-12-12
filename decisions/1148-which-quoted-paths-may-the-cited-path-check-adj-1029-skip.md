---
{
  "id": 1148,
  "title": "Which quoted paths may the cited-path check (adj 1029) skip?",
  "status": "decided",
  "key": "roles.cited-paths-quoted-literals",
  "decided_by": "Jon",
  "created": "2026-12-11",
  "decided_at": "2026-12-11",
  "options": [
    {
      "label": "go-literals",
      "summary": "a missing path in a Go string literal inside a code span is ignored; an existing one is still granted"
    },
    {
      "label": "all-quoted",
      "summary": "skip quoted paths entirely"
    },
    {
      "label": "implement-only",
      "summary": "skip quoted paths only in Implement"
    },
    {
      "label": "keep",
      "summary": "no change"
    }
  ],
  "recommendation": {
    "label": "go-literals",
    "reasoning": "fixture paths in test cases blocked S1144 and S1775"
  },
  "decision": "go-literals",
  "rationale": "Owner chose in this session 2026-12-11 (AskUserQuestion): 'Missing Go literals (Rec)'.",
  "refs": [
    "S1787"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---

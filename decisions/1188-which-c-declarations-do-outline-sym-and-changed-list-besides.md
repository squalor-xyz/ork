---
{
  "id": 1188,
  "title": "Which C# declarations do outline, sym and changed list besides types, constructors, methods and properties?",
  "status": "decided",
  "key": "codemap.csharp-members",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Which C# declarations do outline, sym and changed list besides types, constructors, methods and properties?\nOptions:\n1. none: list only types, constructors, methods and properties.\n2. fields and events: also list fields, constants and events, in sym and changed only, as Go values are in sym.\n3. all members: also list fields, events, delegates, indexers and operators everywhere.\nRecommend: 1 - it covers the reported lookups and keeps the line scanner small.\nDecision key: codemap.csharp-members",
  "decision": "none: list only types, constructors, methods and properties.",
  "rationale": "Answered in ork on 2026-12-15: Which C# declarations do outline, sym and changed list besides types, constructors, methods and properties? (S1798)",
  "refs": [
    "S1798"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

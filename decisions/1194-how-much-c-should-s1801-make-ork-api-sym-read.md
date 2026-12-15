---
{
  "id": 1194,
  "title": "How much C# should S1801 make `ork api sym` read?",
  "status": "decided",
  "key": "codemap.csharp-sym-scope",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How much C# should S1801 make `ork api sym` read?\nOptions:\n1. Parameters only: find record positional parameters, as drafted, and leave other C# declarations to S1798.\n2. Records too: also find the record declaration by its own name, so `BatchItem` resolves as well as its parameters.\n3. Fold into S1798: retire S1801 and specify record parameters as part of the wider C# `sym` support.\nRecommend: 1 - it fixes the reported failure in one small slice and leaves S1798 to set the wider C# scope.\nDecision key: codemap.csharp-sym-scope",
  "decision": "Parameters only: find record positional parameters, as drafted, and leave other C# declarations to S1798.",
  "rationale": "Answered in ork on 2026-12-15: How much C# should S1801 make `ork api sym` read? (S1801)",
  "refs": [
    "S1801"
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

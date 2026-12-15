---
{
  "id": 1181,
  "title": "Spec draft of S1801 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1801-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Two open slices overlap this one. S1798 (v1.4) asks for C# support in `ork api sym`, and its note says `sym` and `changed` are what is left there. S1867 (v1.5) asks for C# classes, methods and records in `outline` and `sym`; adj 1157 records it as a duplicate of S1798. The draft above covers only what this slice's title names. With that scope, `ork api sym BatchItem` still finds nothing.\n\nQuestion: How much C# should S1801 make `ork api sym` read?\nOptions:\n1. Parameters only: find record positional parameters, as drafted, and leave other C# declarations to S1798.\n2. Records too: also find the record declaration by its own name, so `BatchItem` resolves as well as its parameters.\n3. Fold into S1798: retire S1801 and specify record parameters as part of the wider C# `sym` support.\nRecommend: 1 - it fixes the reported failure in one small slice and leaves S1798 to set the wider C# scope.\nDecision key: codemap.csharp-sym-scope",
  "decision": "codemap.csharp-sym-scope: 1 (parameters only).",
  "rationale": "Routine spec-draft question; recommendation taken under Jon's standing take-recommendations rule (session 2026-12-14, Jon: 'keep it going through release')",
  "refs": [
    "S1801"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

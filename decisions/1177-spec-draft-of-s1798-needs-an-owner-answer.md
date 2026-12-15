---
{
  "id": 1177,
  "title": "Spec draft of S1798 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1798-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Question: Does C# support in ork api changed include XAML markup files?\nA slice note says \"C#/XAML members\". The draft covers .cs files, including .xaml.cs code-behind, and says nothing about .xaml markup.\nOptions:\n1. cs only: read .cs files; a changed .xaml file is still listed by path only.\n2. xaml names: also list the changed elements of a .xaml file that carry x:Name, in this slice.\n3. later slice: ship .cs here and file XAML names as a separate slice.\nRecommend: 1 - the reported evidence is all about .cs, and XAML needs a second scanner.\nDecision key: codemap.xaml\n\nQuestion: Which C# declarations do outline, sym and changed list besides types, constructors, methods and properties?\nOptions:\n1. none: list only types, constructors, methods and properties.\n2. fields and events: also list fields, constants and events, in sym and changed only, as Go values are in sym.\n3. all members: also list fields, events, delegates, indexers and operators everywhere.\nRecommend: 1 - it covers the reported lookups and keeps the line scanner small.\nDecision key: codemap.csharp-members",
  "decision": "codemap.xaml: 1 (cs only). codemap.csharp-members: 1 (none).",
  "rationale": "Routine spec-draft question; recommendation taken under Jon's standing take-recommendations rule (session 2026-12-14, Jon: 'keep it going through release')",
  "refs": [
    "S1798"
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

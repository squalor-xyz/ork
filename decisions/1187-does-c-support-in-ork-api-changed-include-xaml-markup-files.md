---
{
  "id": 1187,
  "title": "Does C# support in ork api changed include XAML markup files?",
  "status": "decided",
  "key": "codemap.xaml",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Does C# support in ork api changed include XAML markup files?\nA slice note says \"C#/XAML members\". The draft covers .cs files, including .xaml.cs code-behind, and says nothing about .xaml markup.\nOptions:\n1. cs only: read .cs files; a changed .xaml file is still listed by path only.\n2. xaml names: also list the changed elements of a .xaml file that carry x:Name, in this slice.\n3. later slice: ship .cs here and file XAML names as a separate slice.\nRecommend: 1 - the reported evidence is all about .cs, and XAML needs a second scanner.\nDecision key: codemap.xaml",
  "decision": "cs only: read .cs files; a changed .xaml file is still listed by path only.",
  "rationale": "Answered in ork on 2026-12-15: Does C# support in ork api changed include XAML markup files? (S1798)",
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

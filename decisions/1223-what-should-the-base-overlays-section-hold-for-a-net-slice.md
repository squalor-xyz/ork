---
{
  "id": 1223,
  "title": "What should the Base overlays section hold for a .NET slice?",
  "status": "decided",
  "key": "brief.dotnet-base-section",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: What should the Base overlays section hold for a .NET slice?\nOptions:\n1. Adapt: keep the base-version git show lines, with one sentence that a .NET slice has no overlay or revert command\n2. Leave out: show no Base overlays section for a .NET slice, so the role finds base versions itself\n3. Build C# revert: offer a real base-revert check for C# files, which needs a separate design for copying and building the project\nRecommend: 1 - it removes the misleading text, keeps the useful git show commands and stays small; adj 1154 asked for C# overlays and was noted here as a duplicate, so picking 1 or 2 leaves that request unbuilt\nDecision key: brief.dotnet-base-section",
  "decision": "Adapt: keep the base-version git show lines, with one sentence that a .NET slice has no overlay or revert command",
  "rationale": "Answered in ork on 2026-12-15: What should the Base overlays section hold for a .NET slice? (S1819)",
  "refs": [
    "S1819"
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

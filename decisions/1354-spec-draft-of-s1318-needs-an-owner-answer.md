---
{
  "id": 1354,
  "title": "Spec draft of S1318 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1318-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Where does the check take the strings a slice changes?\nOptions:\n1. Removed phrases line: use the existing `Removed phrases:` line in Implement (adj 1189), which a rename or rewrite step already must write.\n2. Quoted strings in Implement: use every double-quoted string in Implement, with no new marker.\n3. New marker: add a new Implement line that names only output strings, such as `Output strings:`.\nRecommend: 1 - it reuses a marker the spec check already requires and adds no new convention.\nDecision key: speccheck.cli-literal-source",
  "decision": "1 removed phrases line",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1318"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

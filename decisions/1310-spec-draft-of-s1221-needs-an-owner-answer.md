---
{
  "id": 1310,
  "title": "Spec draft of S1221 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1221-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: Which Python modules count as ones a port slice depends on?\nOptions:\n1. imports: the modules the named module imports from its own package, one level deep; this finds store.py and model.py where imported, but not a CLI handler that imports the named module.\n2. imports-and-importers: option 1 plus the modules in the original's folder that import the named module; this also finds the CLI handler, but the list can be long for a widely used module, and a hand-staged copy with no known original gets imports only.\n3. slice-named: only the .py files the slice text names or cites; no import reading, but it misses any module the spec writer did not think of.\nRecommend: 2 - it is the only option that can find all three examples in the slice title without the spec writer naming them.\nDecision key: roles.port-dependency-rule",
  "decision": "Option 2, imports-and-importers: the modules the named module imports from its own package, one level deep, plus the modules in the original's folder that import it; a hand-staged copy with no known original gets imports only.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1221"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

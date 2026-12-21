---
{
  "id": 1374,
  "title": "Spec draft of S1368 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1368-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How does the check learn which symbols a slice deletes?\nOptions:\n1. Marker line: Implement carries a `Deleted symbols:` line naming each symbol in backticks, the way `Removed phrases:` works (adj 1189). The check is exact and has no false hits, but the spec author must write the line.\n2. Verb scan: scan Implement for \"delete\", \"remove\" or \"rename\" followed by a backticked Go identifier or `pkg.name` span. It needs no new spec syntax, but it can flag a symbol that is only mentioned or that moves to another file.\n3. Marker, then verb: use the marker line when present, and fall back to the verb scan when it is absent.\nRecommend: 1 - an explicit marker matches the existing `Removed phrases:` convention and keeps a deterministic check free of prose guessing.\nDecision key: speccheck.deleted-symbols-trigger\n\nQuestion: Which references does the check count?\nOptions:\n1. Same package: Go files in the package directory of the file that declares the symbol, `_test.go` included. This covers the S62 case and is cheap.\n2. Whole checkout: every Go file that references the name. It also catches other packages, but an unexported name gives false hits.\nRecommend: 1 - an unexported symbol such as `repr` can only be used inside its package, and an exported one has `ork api refs` for wider search.\nDecision key: speccheck.deleted-symbols-scope",
  "decision": "1 marker line; 1 same package",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1368"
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

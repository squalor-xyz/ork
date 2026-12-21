---
{
  "id": 1396,
  "title": "Spec draft of S1414 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1414-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: How should the spec check find tests that hard-code a const's value?\nOptions:\n1. Reuse Edited symbols: a const named on the existing `Edited symbols:` line also gets its literal value matched in `_test.go` lines of the package, listed under a new section `Edited const value test lines`.\n2. New marker: a separate `Edited consts:` line in Implement names the consts, and the spec-draft prompt and its golden change too.\n3. Extend the existing list: add the literal-value lines to the `Edited symbol test lines` section instead of a new section.\nRecommend: 1 - it needs no new marker or prompt change, and writers already name the const on that line.\nDecision key: speccheck.edited-const-value",
  "decision": "Reuse Edited symbols: a const named on the Edited symbols line also gets its literal value matched in the package's _test.go lines, under a new section Edited const value test lines.",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1414"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---

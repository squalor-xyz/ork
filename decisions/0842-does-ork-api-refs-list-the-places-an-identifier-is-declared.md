---
{
  "id": 842,
  "title": "Does ork api refs list the places an identifier is declared, or only its other uses?",
  "status": "decided",
  "key": "roles.refs-declarations",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S813 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "every-identifier",
      "summary": "Every identifier: lists each identifier named NAME, so the declaration line appears among the rows (a role still gets the definition from sym)."
    },
    {
      "label": "uses-only",
      "summary": "Uses only: skips the name identifier of a top-level function, method, type, const or var declaration, so only other lines print."
    },
    {
      "label": "mark-declarations",
      "summary": "Mark declarations: lists every identifier and adds `def` to the row of a top-level declaration name."
    }
  ],
  "recommendation": {
    "label": "every-identifier",
    "reasoning": "simplest, deterministic, and it matches the grep a role would otherwise run; options 2 and 3 add a rule that cannot cover fields, parameters or local variables."
  },
  "decision": "every-identifier",
  "rationale": "Taken under Jon's standing delegation (take recommendations on routine owner questions), session 8d711f67, 2026-12-01; chose the recommendation.",
  "refs": [
    "S813"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

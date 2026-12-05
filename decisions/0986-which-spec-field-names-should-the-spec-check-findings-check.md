---
{
  "id": 986,
  "title": "Which spec field names should the spec-check findings check against a Go struct named in Files?",
  "status": "decided",
  "key": "spec.struct-field-names",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1029: S892 named a vendor_out `owner` field, but source.VendorOut (internal/source/source.go) has only Vendor, Reason, Since and Until (json vendor, reason, since, until). The spec check found it by reading; ork has no deterministic finding for it. Any check must decide which words in a spec count as a field name of which struct, or it will flag prose.",
  "options": [
    {
      "label": "dotted",
      "summary": "Flag only a backticked Type.Field span (e.g. `VendorOut.Owner`) when Type is a struct declared in a Go path of Files and Field is neither a Go field nor a json tag name of it",
      "tradeoffs": "No false positives on prose; would not have caught the S892 wording unless specs write Type.Field, so the guide must ask for that form"
    },
    {
      "label": "field-word",
      "summary": "Also flag a backticked lowercase word followed by the word field in an entry that names such a struct (by Go name or its json name), checked against its json tags and Go fields",
      "tradeoffs": "Catches the S892 case; heuristic, may flag a field the slice itself adds unless that is exempted when the struct's file is in Files"
    },
    {
      "label": "drop",
      "summary": "Retire S1029; leave field checks to the spec check's reading",
      "tradeoffs": "No code; the S892 kind of mistake stays a model finding"
    }
  ],
  "recommendation": {
    "label": "dotted",
    "reasoning": "It is deterministic and cannot misread prose; the guide can ask spec authors to cite fields as Type.Field, which also helps the implementer."
  },
  "decision": "dotted",
  "rationale": "Owner chose 'Take all five (Recommended)' for adj 982-986 on 2026-12-05 11:02 ET.",
  "refs": [
    "S1029"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

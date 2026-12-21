---
{
  "id": 1403,
  "title": "Spec draft of S1389 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1389-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-21",
  "context": "Question: Should S1389 fix the one remaining code site, or make ork flag this pattern in later slices?\nThe title says \"flag that JSON null also decodes into a string\", while the recorded sections only fix `ork projects show`. The sections above describe option 1.\nOptions:\n1. Fix the site: print null in the `ork projects show` config block and add no rule or check.\n2. Add a brief rule: ork's role brief text tells roles to check the null case, so the sections need a redraft.\n3. Fix and add rule: do both in this slice, so the sections need a redraft.\nRecommend: 1 - it fixes the one faulty output found in the sites I searched, with a small change and a test.\nDecision key: spec.json-null-decode",
  "refs": [
    "S1389"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    }
  ]
}
---

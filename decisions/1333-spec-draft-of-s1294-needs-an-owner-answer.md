---
{
  "id": 1333,
  "title": "Spec draft of S1294 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1294-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "Question: How should ork tell that a cited name adj does not find is a JavaScript identifier?\nAll options apply only to names adj does not find, so a real key is never dropped. The risk is that a mistyped or unfiled key is silently hidden.\nOptions:\n1. whole-name-js: leave the name out when a .js file in the project holds the whole dotted name, such as state.from, as a complete member access\n2. whole-name-js-py: the same match over .js and .py files, which also covers some of the Python names in S1852\n3. last-part-property: leave the name out when its last part is used as a property (.from) anywhere in a .js file, which catches more names and hides more missing keys\nRecommend: 1 - it covers the reported case with the least chance of hiding a missing key, and S1852 can settle Python separately\nDecision key: spec.cited-js-name",
  "decision": "whole-name-js: leave the name out when a .js file holds the whole dotted name as a complete member access.",
  "rationale": "Jon chose 'Whole name in .js (Recommended)'.",
  "refs": [
    "S1294",
    "S1341",
    "S1369",
    "S1852"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

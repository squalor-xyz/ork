---
{
  "id": 1397,
  "title": "Spec draft of S1415 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1415-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-21",
  "context": "Question: Which calls does the Other callers section list?\nOptions:\n1. Package-qualified calls: calls of the form `pkg.F` in changed files, where the callee is in another package of this module and has an unchanged caller elsewhere. Precise, and matches the S1410 case (`claude.Classify`).\n2. All callees: every function called in a changed file with an unchanged caller. Catches same-package wrappers, but is noisy.\n3. Name list: only callees whose name matches a configured list, such as `Classify`. Quiet, but misses other classifiers.\nRecommend: 1 - it covers the S1410 evidence without flooding the reviewer.\nDecision key: brief.other-callers-scope",
  "refs": [
    "S1415"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 1365,
  "title": "Spec draft of S1350 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1350-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Where does the TestParity to parity/scenarios mapping live\nOptions:\n1. Hardcode in ork: the lint knows `TestParity/NAME` maps to `parity/scenarios/NAME*.json`, and applies only when that directory exists.\n2. Project config: a slicer or ork config value names the test prefix and scenario glob, so other projects can add their own.\n3. Generic file check: warn when any `-run Test/NAME` subtest has no file or directory with that NAME under the package.\nRecommend: 1 - it is the smallest change and fits the one known case (slicer-go). The directory-exists guard keeps it silent in projects with no parity layout.\nDecision key: checks.parity-scenario-lint",
  "decision": "Close as moot: slicer-go parity/ is deleted (slicer-go adj 7), as adj 1359 did for S1332",
  "rationale": "Routine; follows adj 1359 (same case): the parity layout no longer exists, so a lint for it has no use.",
  "refs": [
    "S1350"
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

---
{
  "id": 1514,
  "title": "Spec draft of S1557 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1557-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: Which read-only roles may run `slicer log`?\nThe title says \"for reviewers when the slice's code parses its output\". This widens an allowlist. A spec check and a spec draft already have the command (adj 1427).\nOptions:\n1. shared-list: add `Bash(slicer log*)` to the shared read-only list, so the reviewer, gate, architect and UI pass always have it\n2. reviewer-gate: add it for the reviewer and gate only, as was done for git check-ignore\n3. when-parsed: grant it to the reviewer and gate only when the slice's code parses `slicer log`, which needs a new rule for ork to detect that\n4. brief-denied: add no allow rule, and have the reviewer brief say that `slicer log` is denied\nRecommend: 1 - the command only reads, it matches the choice made for `slicer status` (adj 1264), and a condition would add detection code for no safety gain\nDecision key: launch.read-only-slicer-log",
  "refs": [
    "S1557"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

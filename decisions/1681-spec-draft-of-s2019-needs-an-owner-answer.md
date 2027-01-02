---
{
  "id": 1681,
  "title": "Spec draft of S2019 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2019-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-02",
  "context": "Question: How should ork handle a slice step that tells the Claude implementer to source a script?\nOptions:\n1. brief-note: the implementer brief says not to source scripts and to report a command that fails without that environment; no allowlist change.\n2. allow-entry: add `Bash(. scripts/env.sh)` to the implementer presets; this widens the allowlist to run a script the implementer can edit, and its variables still do not reach the next call.\n3. retire: change nothing; an owner who wants the entry can add it with `ork projects set --allow`.\nRecommend: 1 - it stops the wasted denied call and widens nothing.\nDecision key: brief.implementer-source-script",
  "refs": [
    "S2019"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    }
  ]
}
---

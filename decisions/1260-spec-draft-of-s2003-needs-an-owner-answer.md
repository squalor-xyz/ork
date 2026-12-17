---
{
  "id": 1260,
  "title": "Spec draft of S2003 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2003-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: How should a spec check read the ork ai feedback definition?\nThe title offers an allowlist grant or printing the text in the brief. Options 1 and 2 widen an allowlist by one exact command that only prints embedded text. Grok plan mode gets nothing new under options 1 and 2.\nOptions:\n1. all-read-only: allow exactly `ork ai feedback` for every role on the read-only Claude list\n2. spec-roles-only: allow exactly `ork ai feedback` for spec check and spec draft only\n3. print-in-brief: put the definition in the spec brief when the slice names the command, with no allowlist change\n4. api-feedback: add `ork api feedback`, which the existing `ork api` grant already covers\nRecommend: 1 - smallest change, works for the command slices already name, and reviewers checking the same slice can read it too\nDecision key: launch.read-only-ai-feedback",
  "decision": "Option 1, all-read-only: allow exactly ork ai feedback for every Claude role on the read-only list.",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, AskUserQuestion): picked \"ork ai feedback\", \"slicer status\" and \"go tool cover -func\" for the allowlist.",
  "refs": [
    "S2003"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

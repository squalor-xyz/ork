---
{
  "id": 1454,
  "title": "Spec draft of S2172 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2172-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "The sections above only add the finding texts to the status reply, which `--json` prints. All three options need that. Option 2 would also add `internal/cli/auto.go` and `internal/cli/auto_test.go`. Option 3 would add a new command, with its own files and tests.\n\nQuestion: Where should a spec writer read the findings of a slice the autopilot skipped?\nOptions:\n1. JSON only: `ork auto status --json` (and `ork auto pass --json`) carries them, and the text output stays as it is\n2. JSON and text: the text status also prints each finding on an indented line under its project\n3. New ork api command: a separate read command prints one slice's findings from the last pass\nRecommend: 1 - the writer that hit this was reading `--json`, and the text status stays short\nDecision key: auto.skip-findings",
  "refs": [
    "S2172"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---

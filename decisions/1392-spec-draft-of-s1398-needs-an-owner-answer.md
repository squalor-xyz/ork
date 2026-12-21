---
{
  "id": 1392,
  "title": "Spec draft of S1398 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1398-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: How should the UI brief detect a TUI fixture gap?\nOptions:\n1. Mirror CLI: reuse the S737 rule. Flag added output strings under `internal/tui` when `render_views_test.go` is unchanged, and list the existing fixtures.\n2. Always list: put the fixture names in every TUI UI round, with no diff analysis.\n3. Prompt only: add a line to `internal/roles/prompts/ui.md` asking the pass to name unrendered new states, with no brief section.\nRecommend: 1 - it reuses `addedOutputFragments`, the same decided pattern as the CLI section, and gives the pass concrete strings to check.\nDecision key: ui.tui-fixture-gap",
  "decision": "Mirror CLI: reuse the S737 rule. Flag added output strings under internal/tui when render_views_test.go is unchanged, and list the existing fixtures.",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1398"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---

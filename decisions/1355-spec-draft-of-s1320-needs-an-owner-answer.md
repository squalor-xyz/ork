---
{
  "id": 1355,
  "title": "Spec draft of S1320 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1320-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Which rule decides that a TestRender*Fixture test hardcodes text the slice changes?\nOptions:\n1. Implement span in test body: flag a `TestRender*Fixture` function outside Files whose body contains a backticked Implement span of at least 6 bytes. This follows the S1227 template rule but covers any Files path, so a `.go` source file counts.\n2. Span from a listed file: as option 1, but the span must also occur in a Files path under `internal/`. A span in a Files `.md` file or a docs-only file does not count.\n3. Name the whole test file: flag any `render_test.go` outside Files when Files lists a `.go` file in the same package. This needs no span and flags more often.\nRecommend: 1 - it is the narrowest rule that would have caught `TestRenderAPITestsFixture` (the S1233 Implement would name `Skipped test:`), and it reuses the S1227 span logic.\nDecision key: brief.render-fixture-tests",
  "decision": "1 implement span in test body",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1320"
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

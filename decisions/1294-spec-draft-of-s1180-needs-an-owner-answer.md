---
{
  "id": 1294,
  "title": "Spec draft of S1180 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1180-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Context: in the S1100 case, the `TestUIPassBrief*` tests were existing tests whose expected lists the slice changed. S1100's Failing tests section does not name them; its Files section does. So listing only named and added tests first would not have surfaced them. Only option 3 covers that case. It needs a comparison of each test function with its base version.\n\nQuestion: When a revert entry has tests to show, what happens to the other existing tests of the changed test files?\nOptions:\n1. keep-after: named tests come first, and the other existing tests are still listed, up to 20.\n2. named-only: an entry with a named test lists only named and added tests, and says how many others it left out.\n3. named-and-changed: like named-only, but an existing test whose body differs from the base is listed with the named ones, also when no test is named.\nRecommend: 3 - it drops the unrelated tests and is the only option that would have listed the tests in the S1100 evidence.\nDecision key: brief.overlay-test-lines",
  "decision": "brief.overlay-test-lines = 3, named-and-changed: an entry with a named test lists only named and added tests and says how many others it left out; an existing test whose body differs from the base is listed with the named ones, also when no test is named.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1180"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

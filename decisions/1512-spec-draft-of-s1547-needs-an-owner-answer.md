---
{
  "id": 1512,
  "title": "Spec draft of S1547 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1547-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: S2210 already delivers S1547. Close S1547, or keep it for something S2210 does not do?\nS2210 pins every project to ork's matrix by default and syncs it (adj 1455, adj 1457). Do not start an implementer run for option 1, since there is nothing to change. Option 2 would revise the single source that adj 1455 chose.\nOptions:\n1. close: close S1547 as delivered by S2210, with no code change\n2. any-source: keep S1547 and let each follower name which registered project it follows, which revises adj 1455\nRecommend: 1 - the request's own example is \"default to ork matrix\", and S2210 does that\nDecision key: matrix.live-default-s1547\n\nI ran the `TestMatrixSync` tests, the autopilot, wave-start, run-start and pin/unpin tests, and the CLI status test for the pin, and all passed. I did not run the full suite, `go vet`, `gofmt`, `slicer check` or `adj lint`.",
  "refs": [
    "S1547"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

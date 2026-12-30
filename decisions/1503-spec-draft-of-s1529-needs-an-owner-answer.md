---
{
  "id": 1503,
  "title": "Spec draft of S1529 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1529-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-30",
  "context": "Question: How should a role get an uncached run of an env-prefixed parity Check line?\nOptions:\n1. admit-count1: ork also admits each env-prefixed `go test` Check line with `-count=1` after `test`, as a second exact allowlist entry\n2. goflags-env: ork sets `GOFLAGS=-count=1` in every role's environment, so no role's `go test` is ever served from the cache, at the cost of slower reruns\n3. drop: close the slice with no code and leave caching to the project's own parity harness\nRecommend: 1 - it adds one exact entry only where a line is already admitted, and other test runs keep the cache\nDecision key: launch.check-line-uncached",
  "refs": [
    "S1529"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 1518,
  "title": "Spec draft of S1581 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1581-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Most of this slice is already delivered by S1635. S1871 and S1874 appear to report the same cache download and may be worth closing against S1635 whichever option you choose. S2101 (cleanup of read-only module cache files) is a separate problem.\n\nQuestion: S1635 already pins the Go caches; pin the go env file too, or close S1581?\nRoutine: yes\nOptions:\n1. Pin GOENV: also name the real Go env file, so `go env -w` settings such as GOTOOLCHAIN survive the HOME prefix.\n2. Close as covered: make no code change and close S1581 as delivered by S1635.\nRecommend: 1 - it is a few lines, matches the title's \"toolchain\" and closes part of the residual risk S1635 recorded, though no failure has been seen since.\nDecision key: launch.go-env-file",
  "refs": [
    "S1581"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

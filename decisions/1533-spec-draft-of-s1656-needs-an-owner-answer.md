---
{
  "id": 1533,
  "title": "Spec draft of S1656 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1656-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "S1325 (adj 1357) added a pinned `go run` form for reviewers and gates after this feedback was filed. Its three tests pass in the main checkout; I did not try it in a live reviewer session.\n\nQuestion: Is S1656 already covered by the S1325 go run grant, or should reviewers also get go build -o?\nOptions:\n1. Retire as covered: no change; reviewers and gates use the pinned go run with a trailing --root on their temp dir.\n2. Add build and run: allow go build -o of a worktree command into the role temp dir, and also allow running that binary, which widens the allowlist by two entries.\nRecommend: 1 - the reported need, running the CLI against a scratch project, is met without widening the allowlist.\nDecision key: launch.reviewer-temp-build",
  "refs": [
    "S1656"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

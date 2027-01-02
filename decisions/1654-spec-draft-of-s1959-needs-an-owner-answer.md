---
{
  "id": 1654,
  "title": "Spec draft of S1959 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1959-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Context: I ran the engine tests with a temporary `go test -overlay` copy of the harness, which made the directory through a git wrapper script after a successful add. Only the two waiter tests named above failed. The `Route.MakeDir` field itself was not run.\n\nQuestion: How should the engine harness make the worktree directory on the fake git worktree add?\nRoutine: yes\nOptions:\n1. Route field: add `MakeDir` to `clitest.Route` and set it on the harness's default add route.\n2. Wrapper script: `newHarness` wraps the fake git in a shell script that makes the directory after a successful add, with no change to `clitest`.\nRecommend: 1 - the directory is tied to the route that answers, so a test's own failing add creates nothing, and no shell runs on each git call.\nDecision key: testing.harness-worktree-dir",
  "decision": "testing.harness-worktree-dir: 1 - Route field",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1959 needs an owner answer",
  "refs": [
    "S1959"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

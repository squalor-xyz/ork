---
{
  "id": 1669,
  "title": "Spec draft of S1978 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1978-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: How far should the clitest guard against slicer and adj from PATH reach?\nRoutine: yes\nThe title says to fail \"a test\". A PATH change is process-wide, and parallel tests (`InstallParallel`, used by the engine harness) cannot set it for themselves. Some tests also set PATH to empty (`newWorld` in `internal/cli/cli_test.go`), and changing PATH inside `Install` would alter their exact status output.\nOptions:\n1. Whole test binary: `Run` puts failing `slicer` and `adj` scripts first on PATH and fails the package after the tests, listing each call. It covers parallel tests but does not mark a single test as failed.\n2. Per test: `Install` changes PATH and fails that one test in its cleanup. It names the test but misses `InstallParallel`.\n3. Both: option 1 plus option 2's per-test failure. It gives the widest cover and names serial tests, with more code and special cases for tests that compare PATH.\nRecommend: 1 - one small change that covers every clitest package, including parallel tests, and the call's temp paths usually name the test.\nDecision key: testing.clitest-path-guard",
  "decision": "testing.clitest-path-guard: 1 - Whole test binary",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1978 needs an owner answer",
  "refs": [
    "S1978"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---

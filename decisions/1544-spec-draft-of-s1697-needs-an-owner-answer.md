---
{
  "id": 1544,
  "title": "Spec draft of S1697 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1697-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: Retire S1697 as already covered by S1130?\nRoutine: yes\nS1130 is done, and adj 1268 says it covers S1130 and S1697. Its five focused tests pass in the current checkout. I did not run the full `go test ./...`, `go vet`, `gofmt`, `slicer check` or `adj lint`.\nOptions:\n1. retire: close S1697 as covered by S1130, with no run and no code change\n2. extend: keep S1697 open and say what is still missing, such as another role or vendor, which needs a new spec\nRecommend: 1 - the reported denial is for a reviewer running a temp-dir script, which S1130 now allows for claude and claude-local\nDecision key: launch.reviewer-temp-python-parity",
  "refs": [
    "S1697"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

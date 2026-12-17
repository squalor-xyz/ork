---
{
  "id": 1287,
  "title": "Spec draft of S1169 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1169-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-17",
  "context": "S1169 looks already delivered. I ran the five focused tests in the main checkout and all passed. I did not run `go test ./...`, `go vet ./...`, `gofmt -l .`, `slicer check` or `adj lint`. I did not read the slicer-go S45 slice. S1217, S1370 and S1626 have closely related titles and may be worth the same review. If you retire S1169, the sections above are not needed.\n\nQuestion: Should S1169 be retired as already covered, as S1148 was (adj 1280)?\nOptions:\n1. Retire as covered: close S1169 without a run; a port slice gets its reference file by citing its `../` path.\n2. Run as verification: keep S1169 open and run the no-change sections above.\n3. Add a reference-repo setting: let a project name its reference repo so bare paths and uncited files are readable, which needs a new spec and widens adj 1029.\nRecommend: 1 - the cited-path case works and is tested, and a run with no diff adds nothing.\nDecision key: roles.port-reference-naming",
  "refs": [
    "S1169"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    }
  ]
}
---

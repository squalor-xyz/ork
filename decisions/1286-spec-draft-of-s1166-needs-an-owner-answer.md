---
{
  "id": 1286,
  "title": "Spec draft of S1166 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1166-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "S1166 looks already covered. In the main checkout, the four focused tests in Check passed, as did TestSpecRolesNameCitedPaths. I did not run `go test ./...`, `go vet ./...`, `gofmt -l .`, `slicer check` or `adj lint`. If you retire the slice, the sections above are not needed.\n\nQuestion: Should S1166 be retired as already covered, as S1148 was (adj 1280)?\nOptions:\n1. Retire as covered: close S1166 without a run; a port slice gets its Python file by citing its path, and S1165 handles the bare name.\n2. Run as verification: keep S1166 open and run the no-change sections above.\n3. Flag for implementers too: also list an uncited ported name in the implementer's brief, with no new grant, which needs a new spec after S1165.\nRecommend: 1 - citing the path already works and is tested, and a run with no diff adds nothing.\nDecision key: roles.port-reference-naming",
  "decision": "Retire S1166 as covered, with no run, as S1148 was (adj 1280); S1165 handles the bare name.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1166"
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

---
{
  "id": 1507,
  "title": "Spec draft of S1535 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1535-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: S2210 already makes projects follow ork's matrix. Retire S1535, or add a choice of source project?\nS2210 (done) covers the \"default to ork matrix\" request. The only part of the title it lacks is following a project other than ork, and adj 1455 decided the source is ork's own matrix. S1547 is an open duplicate of S1535.\nOptions:\n1. retire: retire S1535 and S1547 as delivered by S2210; no code changes, and ork stays the only source\n2. any-source: let each project name which registered project it follows; this changes the source decision in adj 1455 and needs a new spec and size\nRecommend: 1 - the request's own example is met, and nothing I read asks for a second source\nDecision key: matrix.live-default-source\n\nI ran the matrix sync tests (`-run TestMatrixSync`), the wave start test, the autopilot pass test and the pin test, and all passed. I did not run `go test ./...`, `go vet`, `gofmt`, `slicer check` or `adj lint`.",
  "refs": [
    "S1535"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---

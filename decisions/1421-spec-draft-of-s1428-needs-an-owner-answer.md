---
{
  "id": 1421,
  "title": "Spec draft of S1428 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1428-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-27",
  "context": "Question: Which Check paths turn the round check red when they are missing after the implementer round?\nOptions:\n1. go-packages: only the `./` or `../` package and file arguments of `go test`, `go vet`, `go build`, `go run` and `gofmt` rows that expect exit 0, in Go worktrees.\n2. all-paths: every path argument the run-start Check lint reads, in any row that expects exit 0 and has no `!`, in Go worktrees; git refs such as origin/main or unquoted search patterns with a slash can turn a good round red.\nRecommend: 1 - it covers the reported failure, and a false red costs a whole implementer round.\nDecision key: checks.missing-path-scope",
  "refs": [
    "S1428"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 1312,
  "title": "Spec draft of S1242 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1242-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-17",
  "decided_at": "2026-12-19",
  "context": "The sections above are written for option 1, the form in the slice title. Option 2 adds an entry and a test case, and option 3 retires the slice. S1627 (\"add go build to the allowed command forms\", also from slicer-go) looks like the same request.\n\nQuestion: go build can write a binary into the worktree; which go build entry should the go preset allow?\nOptions:\n1. plain-only: allow exactly `go build ./...`; accept that a module whose only package is main gets the binary written into its directory.\n2. plain-and-c: also allow exactly `go -C WORKTREE build ./...`, pinned at launch, with the same binary write.\n3. keep-out: add no go build entry and retire the slice; go vet already compiles every package.\nRecommend: 1 - it is what the title and the exact-argument note ask for, and it is the narrowest form that ends the denial.\nDecision key: launch.implementer-go-build",
  "decision": "plain-and-c: allow exactly go build ./... and exactly go -C WORKTREE build ./..., pinned at launch.",
  "rationale": "Jon chose 'Also go -C WORKTREE build'.",
  "refs": [
    "S1242"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

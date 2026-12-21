---
{
  "id": 1394,
  "title": "Spec draft of S1408 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1408-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-21 session",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: Which go list and go env forms may read-only roles run?\nOptions:\n1. Go list glob, go env exact: `go list*` plus the worktree-pinned `go -C * list*`, with the `-toolexec`/`-exec` risk recorded in `globFlagRisks`. `go env` only as the exact forms (plain, GOROOT, GOPATH, GOOS, GOARCH), so `-w` and `-u` stay denied.\n2. Both as globs: `go list*` and `go env*`, plus their `go -C` forms. This accepts that `go env -w` can write the Go config file.\n3. Exact forms only: `go list -tags *` and the exact `go env` forms. This is the narrowest, but it blocks `go list -f` and other plain uses.\nRecommend: 1 - it covers the reported failure (`go list -tags windows`, `go env GOROOT`). It follows the gofmt precedent for the one flag risk and keeps the file-writing `go env -w` denied.\nDecision key: launch.reviewer-go-list-env",
  "decision": "Go list glob, go env exact: go list* plus go -C * list*, with the -toolexec/-exec risk recorded in globFlagRisks; go env only as the exact forms (plain, GOROOT, GOPATH, GOOS, GOARCH), so -w and -u stay denied.",
  "rationale": "Jon picked 'List glob, env exact (Recommended)'.",
  "refs": [
    "S1408"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---

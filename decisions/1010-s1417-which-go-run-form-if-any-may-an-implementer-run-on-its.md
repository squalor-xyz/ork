---
{
  "id": 1010,
  "title": "S1417: which go run form, if any, may an implementer run on its worktree CLI?",
  "status": "decided",
  "key": "launch.implementer-go-run",
  "asked_by": "Claude (spec-ahead subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "adj 987 decided to file a slice so implementers can run the CLI directly (slicer-go S24, S56, S64 asked for go run/go build; they used a throwaway in-package test instead). Today the go preset (internal/engine/perm.go ImplementerPreset) allows go test, go vet, go doc and gofmt only, and the claude-local hook asks the owner for anything else (internal/agent/claude/pretool.go ApprovalPolicy.evaluate). go build is a write: -o writes a file, and go build ./... in a module whose only package is main wrote the binary x into the module dir (checked 2026-12-05 in .scratch). go vet already compiles every package, so no go build form is offered. go run builds into a temp dir and writes nothing itself, but the program it runs inherits the role HOME and XDG dirs, so a CLI subcommand that keeps state (ork daemon restart --rebuild, ork run, a slicer write that walks up to the worktree .slicer) can change the owner state; go test has the same power but tests use t.TempDir. The hook already denies an absolute argument outside the worktree and permitted dirs. adj 998 (shell writes denied at once on claude-local) names sed -i, redirects, tee and interpreter -c forms; a go run of the project CLI is not one of them.",
  "options": [
    {
      "label": "temp-home",
      "summary": "one pinned entry per implementer or part round of a go-preset project: Bash(HOME=T XDG_CONFIG_HOME=T XDG_STATE_HOME=T go -C W run ./cmd/*) with W the worktree and T the role TMPDIR, so the CLI state lands in the temp dir; listed verbatim in the brief Allowed forms",
      "tradeoffs": "keeps CLI state out of the owner home; a longer form that a local model must copy exactly; whether cloud Claude matches an allow rule that starts with env assignments is unverified, so the slice measures it on claude-local first"
    },
    {
      "label": "pinned",
      "summary": "one pinned entry Bash(go -C W run ./cmd/*) with no env prefix",
      "tradeoffs": "short and easy to copy; the CLI runs with the role HOME and XDG dirs, so a state-writing subcommand can change the owner live state (daemon, run records, registry)"
    },
    {
      "label": "keep",
      "summary": "no go run or go build form; implementers keep using an in-package test to see CLI output",
      "tradeoffs": "no new risk; the friction adj 987 filed stays"
    }
  ],
  "recommendation": {
    "label": "temp-home",
    "reasoning": "It gives the decided feature (adj 987) while the worktree boundary still holds for the CLI own state; go build stays out because every form writes a file."
  },
  "decision": "temp-home",
  "rationale": "Jon chose 'temp-home' for adj 1010 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1417",
    "adj-987",
    "adj-998",
    "S1242",
    "S1263",
    "S1325"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

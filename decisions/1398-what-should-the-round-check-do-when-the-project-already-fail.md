---
{
  "id": 1398,
  "title": "What should the round check do when the project already fails a cross-OS vet without the slice's change? ork itself fails the Windows vet today, in files this slice does not touch. CONFIRMED.",
  "status": "decided",
  "key": "checks.cross-os-vet-baseline",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "The reviewer's report marks this owner finding as a blocker.\nEvidence:\nMy probe ran the real `RunCheck` in this worktree with the two exact commands. Darwin passed. Windows exited 1.\nThe Windows errors are at `internal/daemon/runs.go:483` (`undefined: syscall.Kill`), `internal/agent/grok/grok_test.go:656`, `internal/clirun/clirun_test.go:61`, `internal/ipc/ipc_test.go:213` and `internal/agent/claude/claude_test.go:1046`.\nThe diff touches none of those packages, so the failures are on the base too.\n33 Go files in this repo carry a `//go:build` line, for example `internal/engine/proc_unix.go` and `internal/daemon/lock_unix.go`.\nA slice that changes any of them gets \"fix the build for that OS.\" every round (`internal/engine/states.go:1088-1092`). It then uses up its rounds or edits code outside its scope.\nThe release workflow builds only darwin and linux (`.github/workflows/release.yml:43-48`) and also vets freebsd (line 27). I found no Windows support statement in `PROJECT.md`, `README.md` or `docs/`.\nThe slice notes say the owner has not reviewed this spec.\nQuestion: What should the round check do when the project already fails a cross-OS vet without the slice's change? ork itself fails the Windows vet today, in files this slice does not touch. CONFIRMED.\nOptions:\n1. compare-with-base: turn the round red only when the same OS vet passes on the merge base; log a vet that also fails there as advisory\n2. per-project-list: add a project setting that names the OSes to vet, empty by default, and set darwin for ork and windows and darwin for slicer-go\n3. always-red: keep the spec as written and make ork's tree pass the Windows vet in another slice before this one lands\nRecommend: 1 - it still catches the slicer-go S64 case, needs no setting, and blames a slice only for breaks it caused",
  "decision": "1 - compare-with-base: turn the round red only when the same OS vet passes on the merge base; log a vet that also fails there as advisory.",
  "rationale": "Answered in ork on 2026-12-21: What should the round check do when the project already fails a cross-OS vet without the slice's change? ork itself fails the Windows vet today, in files this slice does not touch. CONFIRMED.",
  "refs": [
    "S1406"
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

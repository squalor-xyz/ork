---
{
  "id": 1350,
  "title": "Spec draft of S1303 needs an owner answer",
  "status": "superseded",
  "key": "autopilot.s1303-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How does an implementer run the worktree's own ork api code?\nOptions:\n1. Allow go build: admit `go build` into the implementer allowlist, limited to an output path in `.scratch/`, and run that binary.\n2. Self-exec subcommand: a new `ork api` subcommand (for example `ork api run`) that runs `go run` of the worktree's `cmd/ork` with the given `api` arguments, read-only.\n3. Pre-built binary: ork builds the worktree binary when the implementer starts and exposes its path in the brief, so the implementer needs no build permission.\nRecommend: 2 - it adds no general build permission to the allowlist and works from the existing `ork api` allowlist rule (`Bash(ork api *)`).\nDecision key: api.worktree-binary",
  "decision": "2 self-exec subcommand",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule: it adds no build permission to the allowlist.",
  "superseded_by": 1351,
  "refs": [
    "S1303"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    },
    {
      "date": "2026-12-20",
      "event": "supersede",
      "note": "by 1351"
    }
  ]
}
---

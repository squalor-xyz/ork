---
{
  "id": 1338,
  "title": "Spec draft of S1299 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1299-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Where should the untracked-diff check run?\nOptions:\n1. Repo test: a source-scanning test in `internal/engine` that fails `go test ./...` for ork only, with no new brief text.\n2. Reviewer brief section: an advisory section that lists unhandled reads the slice adds, never blocking the run.\n3. Shared helper: route every per-file read through one function that includes untracked files, which changes the engine's read interface and needs a redraft.\nRecommend: 1 - the pattern is specific to ork's own `branchChange`, and a test catches it for every change at no run cost.\nDecision key: engine.untracked-diff-check",
  "decision": "1 Repo test",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1299"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

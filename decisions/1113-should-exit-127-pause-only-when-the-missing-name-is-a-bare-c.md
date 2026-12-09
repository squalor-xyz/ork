---
{
  "id": 1113,
  "title": "Should exit 127 pause only when the missing name is a bare command looked up on PATH?",
  "status": "decided",
  "key": "checks.missing-tool-scope",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Your decision was to pause on exit 127. As built, a check that exits 127 for a path such as `./scripts/check.sh` (missing from the worktree, or a wrapper script passing on a 127) now pauses with advice to restart the daemon. Before this slice it was a red round the implementer could fix (`internal/engine/check.go:47`, `:58-60`).\nQuestion: Should exit 127 pause only when the missing name is a bare command looked up on PATH?\nOptions:\n1. Bare names only: pause when the missing name has no `/`; a name with `/` stays an ordinary red round for the implementer\n2. Every exit 127: keep the current pause for any exit 127, as built\n3. Bare names plus output: option 1, and the pause also shows the check's \"not found\" line or output tail\nRecommend: 3 - only a bare name can be fixed by restarting the daemon, and the output lets you catch a wrong name\nDecision key: checks.missing-tool-scope",
  "decision": "3",
  "rationale": "Answered in ork on 2026-12-09: Should exit 127 pause only when the missing name is a bare command looked up on PATH?",
  "refs": [
    "S1641"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---

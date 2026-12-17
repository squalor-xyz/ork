---
{
  "id": 1274,
  "title": "Spec draft of S1138 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1138-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "`roles.cited-reference-paths` (adj 1029) lists S1138 in its refs but decides only for paths the slice cites, not for paths in an owner answer. If you pick `read-flag` below, Files also needs `internal/cli/run.go`, `internal/cli/cli.go`, `internal/cli/ai_instructions.md`, `testdata/golden/usage.txt`, `internal/daemon/runs.go`, `internal/engine/engine.go` and `internal/runrec/record.go`. The TUI answer path would have no way to grant unless you ask for one.\n\nQuestion: How does an owner answer grant read access to a path?\nOptions:\n1. read-flag: `ork answer RUN TEXT --read PATH` (repeatable) stores the paths on the answered question; words in TEXT grant nothing, and a refused or missing PATH is rejected at once\n2. answer-text: every absolute or ../ path written in the answer text is granted, under the cited-path rules; works from the CLI and TUI, but \"do not read /x\" would also grant /x\nRecommend: 1 - a sandbox grant should be an explicit act, not inferred from free text\nDecision key: roles.answer-read-grant\n\nQuestion: Which rounds get a path an owner answer granted?\nOptions:\n1. whole-run: every later round of every role in the run, as cited paths and settled answers already apply\n2. asking-role: only later rounds of the role that asked the question\nRecommend: 1 - the reviewer and gate usually need the same reference and Check line as the implementer\nDecision key: roles.answer-read-grant-scope",
  "decision": "roles.answer-read-grant = 1, read-flag: ork answer RUN TEXT --read PATH, repeatable. roles.answer-read-grant-scope = 1, whole-run: read-only, every later round of every role until the run ends.",
  "rationale": "Jon chose this option in the orchestrator session on 2026-12-17 (interactive question).",
  "refs": [
    "S1138"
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

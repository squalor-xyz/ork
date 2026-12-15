---
{
  "id": 1184,
  "title": "Spec draft of S1803 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1803-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "The Files, Failing tests and Check sections above cover only the comparison itself. The surface's files and tests can be added once the first question is answered.\n\nOption 1 below would also touch `internal/cli/api.go`, `internal/cli/api_test.go`, `internal/cli/cli.go`, `testdata/golden/usage.txt`, `internal/cli/render_test.go`, `internal/agent/claude/pretool.go`, `internal/engine/brief.go`, `docs/guide.md` and `docs/state.md`.\n\nQuestion: How is the move-only checker run?\nOptions:\n1. api-command: a read-only `ork api moved` that reviewer and gate briefs name; it diffs like `ork api changed`, prints at most 150 lines and exits 0 whether or not lines differ.\n2. brief-section: ork runs it itself and adds an advisory section to reviewer and gate briefs; this also needs a rule for which slices count as refactors.\n3. both: the command, plus the advisory section.\nRecommend: 1 - a role runs it when a slice is a move, so no new way to mark refactor slices is needed.\nDecision key: move-check.surface\n\nQuestion: Which changed lines may the move-only checker ignore?\nOptions:\n1. none: every removed and added line must match exactly, so new package, import and license lines of a split file are listed for the reviewer to judge.\n2. blank: blank lines are left out; all other lines must match exactly.\n3. boilerplate: blank lines, package clauses, import lines and license headers are left out.\nRecommend: 1 - it proves a verbatim move and can never hide a real change.\nDecision key: move-check.line-match",
  "decision": "move-check.surface: 1 (api-command). Ignored lines: 1 (none).",
  "rationale": "Routine spec-draft question; recommendation taken under Jon's standing take-recommendations rule (session 2026-12-14, Jon: 'keep it going through release')",
  "refs": [
    "S1803"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

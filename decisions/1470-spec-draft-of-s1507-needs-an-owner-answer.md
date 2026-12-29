---
{
  "id": 1470,
  "title": "Spec draft of S1507 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1507-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "The draft leaves both choices below open. After you answer, Implement steps 2, 4 and 6 and the first test need the chosen behavior written in.\n\nQuestion: Should an unscoped Grep be denied, or rewritten to exclude the two folders?\nOptions:\n1. Deny: the hook denies the call and the reason tells the role how to scope it. This fits the three files listed.\n2. Rewrite: the hook allows the call with the exclusion added to its input. This also needs `cmd/ork/main.go`, `cmd/ork/hook_test.go` and `internal/daemon/approval.go`, plus a probe of how the Claude CLI treats a rewritten input and a role's own `glob`.\nRecommend: 1 - it matches the hook's existing corrective denials and depends on no unprobed CLI behavior.\nDecision key: roles.grep-unscoped-guard\n\nQuestion: Which role sessions does the Grep guard cover?\nOptions:\n1. Local only: `claude-local` roles; cloud hook behavior stays as adj 497 decided.\n2. All hooked: `claude-local` roles and cloud `claude` write roles, which widens the paths-only cloud hook of adj 497 by this one rule.\n3. Every Claude role: also add the hook to cloud read-only roles, which have none today; this adds `internal/daemon/runner.go` and `internal/agent/claude/args.go` and makes the slice larger.\nRecommend: 2 - it covers the implementer named in the title's evidence, whatever its Claude vendor, without adding a hook to any session. Codex and Grok roles run no such hook under any option.\nDecision key: roles.grep-guard-scope",
  "refs": [
    "S1507"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---

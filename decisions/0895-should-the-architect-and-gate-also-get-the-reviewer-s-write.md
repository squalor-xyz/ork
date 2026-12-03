---
{
  "id": 895,
  "title": "Should the architect (and gate) also get the reviewer's write grant for its own role temp dir, or should their briefs say they cannot write there?",
  "status": "decided",
  "key": "roles.architect-temp-write",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S931: on run ork-20261203-080136-5393099a (S900) the Claude architect's Write to its temp dir probe_test.go was denied (Path is outside allowed working directories). adj 541 (roles.read-only-temp-write) decided reviewer-only; internal/daemon/runner.go:59 and internal/engine/brief.go:207 grant only RoleReviewer, while architect.md:17, gate.md:18, spec-check.md:18, spec-draft.md:18 and carve.md:18 all say the role may write scratch files in its temp dir.",
  "options": [
    {
      "label": "extend",
      "summary": "Give the architect the same Edit/Write grant and --add-dir for its own process temp dir that adj 541 gives the reviewer (cloud Claude and claude-local); supersedes adj 541 for the architect",
      "tradeoffs": "Small change in internal/agent/claude/args.go, internal/daemon/runner.go:59 and internal/engine/brief.go:207; architect probes (as on S900, which produced a later finding) work; one more role can write outside the tree, only under its own temp dir"
    },
    {
      "label": "extend-all",
      "summary": "Give every read-only Claude role whose prompt promises temp-dir scratch files (architect, gate, spec check, spec draft, carve) the same grant",
      "tradeoffs": "Widest; spec roles and the gate gain write rights they rarely need"
    },
    {
      "label": "brief-only",
      "summary": "Keep adj 541 reviewer-only; the brief of a read-only non-reviewer says it cannot write files and must not run probe tests that need a written file",
      "tradeoffs": "No permission change; the architect loses probe tests and the prompts (architect.md:17 and others) must stop promising scratch files"
    }
  ],
  "recommendation": {
    "label": "extend",
    "reasoning": "The architect prompt (internal/roles/prompts/architect.md:17) already promises scratch files in its temp dir, the S900 architect needed a probe test for its finding, and the grant is limited to the role's own temp dir as for the reviewer (S510)."
  },
  "decision": "extend",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Extend to architect (Recommended)'",
  "refs": [
    "S931",
    "adj 541"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1406,
  "title": "How does a read-only Codex reviewer or gate run go test?",
  "status": "decided",
  "key": "roles.codex-reviewer-scratch",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "chat reply, Claude Code session on the Studio, 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Under -s read-only go test cannot create its work directory, so a codex reviewer or gate cannot run a test (S2170).",
  "options": [
    {
      "label": "scratch-folder",
      "summary": "start the role in its temp directory with -s workspace-write, so only its temp directories are writable and the worktree stays read-only"
    },
    {
      "label": "no-tests",
      "summary": "keep -s read-only and tell the role in its brief not to run tests; it judges from the diff and the check log"
    }
  ],
  "recommendation": {
    "label": "scratch-folder",
    "reasoning": "Probed 2026-12-27 with codex-cli 0.175.0 and qwen4-35b-a3b on codex-local: from a scratch -C directory go test passed and a write to the worktree was refused, fresh and resumed. It is the UI pass pattern (adj 685, 852)."
  },
  "decision": "scratch-folder",
  "rationale": "Asked whether to record the scratch-folder decision and fill in S2170, after a recommendation of the scratch folder over telling reviewers not to run tests, Jon answered 'Yes' (2026-12-27).",
  "refs": [
    "S2170",
    "685",
    "852"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---

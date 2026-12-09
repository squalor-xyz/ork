---
{
  "id": 1020,
  "title": "How does adj 974 (all-roles) reach cloud claude roles, whose hook defers to the CLI allowlist under adj 498 (S1250)?",
  "status": "decided",
  "key": "roles.allowlist-trailing-redirect-cloud",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:20 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "adj 974 decided all-roles: an allowed call that only adds a trailing 2>&1 should match for all roles and vendors. S1225 landed the claude-local form: dropStderrToStdout runs only inside ApprovalPolicy.evaluate (internal/agent/claude/pretool.go), and Evaluate turns every non-deny answer into DecisionDefer when PathsOnly is set, which the daemon sets for vendor claude (internal/daemon/approval.go, prepareApproval). adj 498 (launch.cloud-hook-passthrough) decided the cloud hook defers to the CLI's own allowlist, so the cloud claude CLI's --allowedTools matcher decides a trailing 2>&1 call today. Codex roles have no per-command allowlist (sandbox_mode in internal/agent/codex/codex.go, decision 100), so they are not affected. Widening to cloud claude needs one of the options below.",
  "options": [
    {
      "label": "hook-allow",
      "summary": "under PathsOnly, the hook returns allow (not defer) for a Bash call whose command with a trailing 2>&1 dropped matches a Bash( allowlist rule; narrows adj 498 for that one case",
      "tradeoffs": "small change in Evaluate; the hook starts allowing on cloud for the first time, so adj 498 is narrowed"
    },
    {
      "label": "extra-rules",
      "summary": "ork adds a 'PATTERN 2>&1' twin of each Bash( rule to the cloud --allowedTools list, so the CLI's own matcher decides as adj 498 says",
      "tradeoffs": "no hook change; doubles the Bash rules on the command line; relies on the CLI matching the twin literally"
    },
    {
      "label": "measure-first",
      "summary": "no code until a cloud claude run is seen asking for a trailing 2>&1 call; adj 974 stays met by S1225 for local",
      "tradeoffs": "no cost; cloud claude may already allow these calls in its own matcher, which is not verified"
    }
  ],
  "recommendation": {
    "label": "measure-first",
    "reasoning": "No cloud evidence is on record: both adj 955 and the S1106 call came from claude-local; check the cloud CLI's matcher before narrowing adj 498 or doubling rules."
  },
  "decision": "measure-first",
  "rationale": "Jon chose 'measure-first (Recommended)' for adj 1020 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1250",
    "S1225",
    "adj 974",
    "adj 498"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

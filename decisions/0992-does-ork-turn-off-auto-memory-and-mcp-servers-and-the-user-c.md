---
{
  "id": 992,
  "title": "Does ork turn off auto memory and MCP servers (and the user CLAUDE.md) for a claude-local round?",
  "status": "decided",
  "key": "roles.local-session-extras",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~12:55 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "From the owner-pasted local-implementer advice (2026-12-05, section 4: disable unneeded MCP servers, keep CLAUDE.md short). A claude-local round passes --system-prompt-file, --tools (six tools, adj 352) and --disable-slash-commands, but no --bare (it skips the approval hook, docs/design.md) and no --strict-mcp-config, and sets no CLAUDE_CODE_DISABLE_AUTO_MEMORY (internal/agent/claude/args.go Spec.Args; internal/daemon/runner.go claudeEnv). Claude Code docs (code.claude.com/docs/en/memory, read 2026-12-05): auto memory loads up to the first 200 lines or 25KB of MEMORY.md and is shared by all worktrees of one repo; CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 turns it off; claudeMdExcludes skips named CLAUDE.md files. claude --help 2.1.337: --strict-mcp-config uses only --mcp-config servers. Cloud probe fixtures (testdata/vendors/claude/02-stream-json.stdout) show an MCP server and memory_paths loaded. Not verified: whether claude-local's own config loads MCP servers, the orchestrator's MEMORY.md, ~/.claude/CLAUDE.md and AGENTS.md into a local round, or how many tokens they cost; a claude-local round's stream init event (mcp_servers, memory_paths, tools) would show it. Goal (Jon, 2026-12-05): keep local rounds under about 64K.",
  "options": [
    {
      "label": "trim",
      "summary": "claude-local rounds get CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 and --strict-mcp-config (no MCP servers); CLAUDE.md and AGENTS.md still load",
      "tradeoffs": "cheap, no rule text lost (the orchestrator's memory notes are not implementer guidance); saves nothing if claude-local loads no MCP servers or memory today"
    },
    {
      "label": "trim-all",
      "summary": "as trim, plus a claudeMdExcludes entry in the role's --settings for the user-level ~/.claude/CLAUDE.md; the project AGENTS.md still loads",
      "tradeoffs": "saves the most fixed context; the user CLAUDE.md holds global rules (no commit, sandbox) that the role prompt only partly repeats"
    },
    {
      "label": "measure",
      "summary": "first record a claude-local round's init event (mcp_servers, memory_paths) and first-turn tokens, then decide",
      "tradeoffs": "no behavior change until evidence; costs one more slice and a run"
    },
    {
      "label": "leave",
      "summary": "no change",
      "tradeoffs": "no work; any loaded extras stay in every local turn"
    }
  ],
  "recommendation": {
    "label": "trim",
    "reasoning": "Both switches only remove context an implementer does not need, cost no rule text, and are documented flags or variables; the user CLAUDE.md is a larger call, so it stays out."
  },
  "decision": "trim",
  "rationale": "Jon chose 'Trim (Recommended)': claude-local rounds get CLAUDE_CODE_DISABLE_AUTO_MEMORY=1 and --strict-mcp-config.",
  "refs": [
    "S1240",
    "S1245"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

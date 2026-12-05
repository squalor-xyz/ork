---
{
  "id": 998,
  "title": "S1364: does the claude-local approval hook deny shell file writes (and home-dir reads) at once with a corrective reason, instead of asking the owner?",
  "status": "decided",
  "key": "roles.local-shell-write-deny",
  "asked_by": "Claude (spec-ahead subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~14:40 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "2026-12-05 S983 claude-local (qwen3.6-35b-a3b): after Edit failed, the model asked sed -i '373a...' FILE (call 23), head -n 373 FILE > FILE2 (call 25) and python3 -c '... open(...)' (call 32), and after a session reset head -150 ~/.claude/projects/.../SESSION.jsonl. Each is not covered by the allowlist, so it blocked on the owner or orchestrator (adj 330, roles.local-approval-ask = block; internal/agent/claude/pretool.go ApprovalPolicy.evaluate returns ask). A deny reason reaches the model at once. adj 993 chose allow over corrective-deny for read-only pipes; this question is only about Bash calls that write files or read the home directory. Today an outside absolute path already denies; a leading tilde asks.",
  "options": [
    {
      "label": "deny-at-once",
      "summary": "on claude-local only, deny without an owner question a Bash call that writes a file (sed -i or --in-place, perl -i, any > or >> redirect other than the trailing 2>&1 of S1225, tee, or a python/python3/perl/ruby/node -c or -e program) with 'edit files with the Edit tool only; Read the file again and Edit it', and a call with a leading ~ or $HOME word with 'only paths inside the worktree; your progress note is progress-implementer.md'; every other uncovered call still asks (narrows adj 330)",
      "tradeoffs": "no owner wait for calls the owner would deny anyway; the model retries at once; a legitimate interpreter call (python3 -c to compute something) can no longer be allowed by the owner in that run"
    },
    {
      "label": "deny-writes-only",
      "summary": "as deny-at-once for writes; tilde and $HOME words keep asking",
      "tradeoffs": "smaller change; the transcript-read shape keeps costing a wait"
    },
    {
      "label": "keep",
      "summary": "adj 330 as is; every uncovered call asks",
      "tradeoffs": "no change; each shell rewrite costs an owner wait of minutes"
    }
  ],
  "recommendation": {
    "label": "deny-at-once",
    "reasoning": "These calls are never allowed for a local role, so the wait buys nothing; a corrective reason points the model back to Edit and to its progress note."
  },
  "decision": "deny-at-once",
  "rationale": "Jon chose 'Deny at once (Recommended)' for claude-local shell file writes and home-dir reads.",
  "refs": [
    "S1364",
    "adj-330",
    "adj-993"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "amend",
      "note": "context",
      "was": {
        "context": "2026-12-05 S983 claude-local (qwen3.6-35b-a3b): after Edit failed, the model asked sed -i '373a...' FILE (call 23), head -n 373 FILE > FILE2 (call 25) and python3 -c '... open(...)' (call 32), and after a session reset head -150 ~/.claude/projects/.../SESSION.jsonl. Each is not covered by the allowlist, so it blocked on the owner or orchestrator (adj 330, roles.local-approval-ask = block; internal/agent/claude/pretool.go ApprovalPolicy.evaluate returns ask). A deny reason reaches the model at once. adj 993 chose allow over corrective-deny for read-only pipes; this question is only about calls that write files or read the home directory, which no owner should allow for a local role. Today an outside absolute path already denies; a leading tilde asks."
      }
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---

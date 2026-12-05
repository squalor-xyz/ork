---
{
  "id": 993,
  "title": "Does the claude-local approval hook deny a piped command of allowed or read-only stages at once, with a corrective reason, instead of asking the owner?",
  "status": "decided",
  "key": "roles.local-corrective-deny",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~12:55 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S1106 claude-local run ork-20261205-162736-d5c37247 (2026-12-05) raised 8 permission questions in implementer round 1: three ork api outline FILE --match a|b|c (unquoted pipe), four go test ... 2>&1 (S1225 fixes these, adj 955), one head -580 FILE | tail -20. Each stopped the model until the owner answered, often 5-7 minutes. local-system.md already says one command per call and no pipes; the model ignores it. Today a call the allowlist does not cover always blocks for the owner (adj 330, roles.local-approval-ask = block; internal/agent/claude/pretool.go ApprovalPolicy.evaluate). A PreToolUse deny reason is shown to the model, so a deny that names the allowed form lets it continue at once. Jon, 2026-12-05 about 12:05 ET: 'Better to verify what it's doing and fix what is going wrong, than move it to cloud'.",
  "options": [
    {
      "label": "corrective-deny",
      "summary": "deny at once when the command is only stages joined by unquoted | and every stage starts with an allowlisted command or a read tool (head, tail, cat, sed, grep, wc, sort, uniq); the reason names the allowed form (Read with offset and limit or the Grep tool; one --match per name; one -run name per command); every other uncovered call still blocks for the owner (narrows adj 330)",
      "tradeoffs": "no wait and no widened grant; the model must retry the right form, and an owner who would have allowed the pipe no longer sees it (it is still logged as a denied command)"
    },
    {
      "label": "allow-read-only-pipes",
      "summary": "allow such a pipe outright when every stage is read-only (widens the allowlist)",
      "tradeoffs": "fastest for reads, but a read through a pipe bypasses the 150-line Read cap and the read log, and the read-only judgement of each stage is a new allowlist surface"
    },
    {
      "label": "block",
      "summary": "keep adj 330; every uncovered call waits for the owner",
      "tradeoffs": "no change; local rounds keep losing minutes per ask"
    }
  ],
  "recommendation": {
    "label": "corrective-deny",
    "reasoning": "It removes the wait for the shapes seen in S1106 without granting anything new; unknown calls still reach the owner as adj 330 decided."
  },
  "decision": "allow-read-only-pipes",
  "rationale": "Jon chose 'Allow read-only pipes' over the corrective-deny recommendation: allow a pipe outright when every stage is read-only.",
  "refs": [
    "S1354",
    "S1348",
    "S1225"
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

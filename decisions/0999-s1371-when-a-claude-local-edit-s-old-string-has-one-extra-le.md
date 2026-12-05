---
{
  "id": 999,
  "title": "S1371: when a claude-local Edit's old_string has one extra leading tab on every line, does the approval hook rewrite the call, deny it with the fix, or leave it to the prompt?",
  "status": "decided",
  "key": "roles.local-edit-tab-fix",
  "asked_by": "Claude (spec-ahead subagent)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~14:40 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "2026-12-05 S983 claude-local transcript 3c2c0ee7: 4 Edit calls failed 'String to replace not found' because old_string carried one extra leading tab on every line (the model copied the tab after Read's line number); after each it tried sed -i, a head redirect or python3 to write the file (6 owner asks, about 40 min). Today the hook allows an allowlisted Edit without reading the file (internal/agent/claude/pretool.go, ApprovalPolicy.evaluate), and hookOutput prints only permissionDecision and its reason (cmd/ork/main.go). Claude Code's PreToolUse output can carry updatedInput, which replaces the tool input (general knowledge of Claude Code hooks; not yet verified against claude-local in this repo). S1371 also adds two prompt lines to internal/roles/prompts/local-system.md; those do not depend on this answer.",
  "options": [
    {
      "label": "rewrite",
      "summary": "when old_string is not in the file but removing one leading tab from each line of old_string and new_string gives exactly one match, allow with updatedInput holding the corrected strings",
      "tradeoffs": "the Edit succeeds first time; the hook changes the model's call (the first hook that edits tool input), relies on updatedInput working under claude-local, and the model does not learn its mistake"
    },
    {
      "label": "corrective-deny",
      "summary": "in the same case, deny at once with a reason that names the fix: 'old_string has one extra leading tab on every line; the tab after the Read line number is not in the file; retry with one tab fewer'",
      "tradeoffs": "no tool-input change and no wire change; costs one more model turn per mistake"
    },
    {
      "label": "prompt-only",
      "summary": "no hook change; only the local-system.md lines",
      "tradeoffs": "smallest; the model ignored similar prompt rules before (adj 993 context)"
    }
  ],
  "recommendation": {
    "label": "corrective-deny",
    "reasoning": "It removes the failure loop without the hook rewriting a file edit; the extra model turn is cheap next to an owner wait, and it needs no updatedInput support that is not yet verified for claude-local."
  },
  "decision": "corrective-deny",
  "rationale": "Jon chose 'Corrective deny (Recommended)' for Edit calls with one extra leading tab per line.",
  "refs": [
    "S1371",
    "adj-330"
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

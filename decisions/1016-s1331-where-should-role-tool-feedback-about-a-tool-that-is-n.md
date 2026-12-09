---
{
  "id": 1016,
  "title": "S1331: where should role tool feedback about a tool that is not a registered project (Bash, Grep, adj) be filed?",
  "status": "decided",
  "key": "feedback.unregistered-tool",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~00:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "adj 412 (feedback.target, decided registered) files an entry in the registered project the tool names, else in the run's own project with the tool in the title (ToolFeedbackTarget, internal/engine/toolfeedback.go). In slicer-go this filed seven non-port items keyed tool-feedback-adj-*, -bash-*, -grep-* (S47-S51, S53, S57), five repeating ork S1106; the owner moved and retired them on 2026-12-05. A change narrows adj 412. Spec-ahead writer 2026-12-06 did not choose.",
  "options": [
    {
      "label": "harness-tools-to-ork",
      "summary": "Entries whose tool is a role harness tool (Bash, Read, Edit, Write, Grep, Glob, adj, the sandbox or allowlist) go to the ork project; other unregistered tools stay in the run's project",
      "tradeoffs": "Fixes the evidence; size S; needs a fixed tool list in code"
    },
    {
      "label": "all-unregistered-to-ork",
      "summary": "Every entry whose tool is not a registered project goes to ork",
      "tradeoffs": "Simplest; size S; feedback about a project's own tooling (its test runner, scripts) also lands in ork"
    },
    {
      "label": "keep",
      "summary": "Keep adj 412 as is; the owner moves items by hand",
      "tradeoffs": "No change; the hand moves continue"
    }
  ],
  "recommendation": {
    "label": "harness-tools-to-ork",
    "reasoning": "The harness tools are ork's sandbox and briefs; a project's own tools still file in the project."
  },
  "decision": "harness-tools-to-ork",
  "rationale": "Jon chose 'Harness tools to ork (Recommended)' for adj 1016; this changes how adj 412 applies to unregistered harness tools.",
  "refs": [
    "S1331",
    "412"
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

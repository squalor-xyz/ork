---
{
  "id": 1008,
  "title": "S1405: how does ork keep a claude-local round from failing on Claude Code's 600000 ms API timeout when several local roles share the server?",
  "status": "decided",
  "key": "roles.local-api-timeout",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~22:25 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "2026-12-05 ~19:03 ET: S1390 and S1362 claude-local round 1 exited unclassified 'Request timed out ... set API_TIMEOUT_MS above the limit in force (600000 by default)' after ~50 min each, while four local runs (ork S1390, S1362; slicer-go S64, S56) shared the server. claudeEnv (internal/daemon/runner.go) sets only TMPDIR and BASH_MAX_OUTPUT_LENGTH for claude-local. LocalSlotCap (internal/engine/vendors.go) is 4, one pool across projects (adj 187); a local run reserves one slot for its life.",
  "options": [
    {
      "label": "timeout",
      "summary": "claudeEnv sets API_TIMEOUT_MS=1800000 (30 minutes) for claude-local, replacing an inherited value; the cap stays 4",
      "tradeoffs": "One env line; turns survive a busy server but each turn stays slow"
    },
    {
      "label": "cap-2",
      "summary": "LocalSlotCap becomes 2 (supersedes adj 187); no env change",
      "tradeoffs": "Less contention, faster turns; halves local throughput; a turn can still pass 10 minutes"
    },
    {
      "label": "both",
      "summary": "API_TIMEOUT_MS=1800000 for claude-local and LocalSlotCap 2 (supersedes adj 187)",
      "tradeoffs": "Fixes the failure and the contention; halves local throughput"
    },
    {
      "label": "measure-first",
      "summary": "No change yet; log per-turn latency against concurrent local runs, then choose",
      "tradeoffs": "Evidence before a change; the timeouts go on meanwhile"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "The timeout loses about 50 minutes of work per hit; the 30-minute value stays under the 90-minute local limit (adj 315). The owner's working convention is 2 local runs total, so cap 2 matches how the owner already runs."
  },
  "decision": "both",
  "rationale": "Jon chose 'Both (Recommended)' for adj 1008: 30-min API_TIMEOUT_MS for claude-local and LocalSlotCap 2, superseding adj 187.",
  "supersedes": [
    187
  ],
  "refs": [
    "S1405"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    },
    {
      "date": "2026-12-05",
      "event": "supersede",
      "note": "supersedes 187"
    }
  ]
}
---

---
{
  "id": 972,
  "title": "What starts a spec-ahead pass, and who pays for it (S863)?",
  "status": "decided",
  "key": "wave.spec-ahead-trigger",
  "tags": [
    "wave"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "S863 keeps a buffer of ready slices by drafting specs ahead of waves; adj 857 decided batch-review (ork applies drafts that pass the read-only spec check and lists them in a drafted-not-reviewed queue). The parts exist: daemon spec.draft and spec.draft-apply (internal/daemon/specdraft.go, S179), spec.check, and the spec lock (specMu) that serializes them. Not decided: what starts a pass. Each pass spends model tokens on several spec-draft and spec-check rounds, so starting it unattended is a cost call, and the trigger fixes the interface. Today the outer session does it by hand with an opus subagent (buffer 8, batches of 5). Spec-ahead writer 2026-12-05 did not choose.",
  "options": [
    {
      "label": "command",
      "summary": "A one-shot ork wave spec-ahead PROJECT [--buffer N] [--batch K] that counts ready slices, drafts, applies and spec-checks the next K unspecced ones by priority, and records them in the drafted-not-reviewed list; the orchestrator runs it each tick",
      "tradeoffs": "Spend only when a caller runs it; size M; the orchestrator still has to call it"
    },
    {
      "label": "wave-flag",
      "summary": "ork wave start ... --spec-ahead N starts a background daemon pass after the launch when fewer than N slices are ready",
      "tradeoffs": "Ties the spend to a wave start the owner or orchestrator chose; size L (background job, queueing behind spec checks)"
    },
    {
      "label": "project-setting",
      "summary": "ork projects set NAME --spec-ahead N; the daemon checks the ready count on its own tick and drafts in the background at low priority",
      "tradeoffs": "Fully unattended, matches the S863 proposal; size L; spends tokens with no caller, so it needs a budget cap and a pause path"
    }
  ],
  "recommendation": {
    "label": "command",
    "reasoning": "Deterministic and small, reuses spec.draft, spec.draft-apply and spec.check as they are, and keeps the spend behind an explicit call; the flag or setting can wrap the command later."
  },
  "decision": "command",
  "rationale": "Jon chose 'command' for adj 972 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S863",
    "S179",
    "adj 857"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

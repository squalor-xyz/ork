---
{
  "id": 825,
  "title": "Where do the relay report's run, round and by-model numbers come from?",
  "status": "decided",
  "key": "stats.report-source",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S839 spec, 2026-12-01. Measured today: slicer's ledger holds 1040 runs with vendor, model, phase and gate verdict per step (slicer relay-run list --json); ork status --json holds 116 runs (state.runs-retention keeps 100 finished). docs/boundaries.md:9 says relay-run statistics are slicer's and ork displays them (adj 313). slicer relay-run stats --json already gives per_run implementer_rounds, fix_rounds, gate_rounds, gate_fails (../slicer/docs/agents.md:618); it has no per-model aggregate and no slicer item plans one. S386 (open) folds ork's run records for tokens, cost and exits per role and model.",
  "options": [
    {
      "label": "slicer-adds",
      "summary": "file a slicer item to add a by_model aggregate (role, vendor, model: steps, done, fail, gate pass/fail) to relay-run stats --json; ork displays it and takes rounds from per_run; S839 waits on that slicer item",
      "tradeoffs": "keeps the boundary; full history; blocks S839 on a slicer release"
    },
    {
      "label": "ork-folds-ledger",
      "summary": "ork folds slicer relay-run list --json steps itself (full history), with a new carve-out sentence in docs/boundaries.md",
      "tradeoffs": "full history now; second place that computes relay statistics"
    },
    {
      "label": "run-records",
      "summary": "ork folds its own run records as relay-snapshot.py does (adds tokens and cost, reuses S386's fold) but covers only the last 100 runs",
      "tradeoffs": "no slicer change; numbers shift as old runs are pruned; duplicates S386"
    }
  ],
  "recommendation": {
    "label": "slicer-adds",
    "reasoning": "Matches boundaries.md:9 and adj 313; the ledger already has the fields, slicer only lacks the fold. Cost and tokens stay S386's."
  },
  "decision": "slicer-adds",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Accept all (Recommended)' for adj 825-832; chose the recommendation.",
  "refs": [
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

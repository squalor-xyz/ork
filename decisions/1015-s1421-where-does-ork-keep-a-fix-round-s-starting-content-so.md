---
{
  "id": 1015,
  "title": "S1421: where does ork keep a fix round's starting content so a base overlay can revert only that round's change?",
  "status": "decided",
  "key": "engine.fix-round-overlay",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~00:10 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "adj 1013 filed S1421 (slicer-go S56 gate: overlay-1 reverts all of common.go plus five files, so the new fix-round test goes red for an earlier round's change). baseOverlaySection (internal/engine/baseoverlay.go) reverts each changed file to the merge base only. No role commits and ork records no per-round snapshot of the worktree (runrec has only StartTreeSHA256, a hash), so a round-only overlay needs new stored state. Spec-ahead writer 2026-12-06 did not choose.",
  "options": [
    {
      "label": "write-tree",
      "summary": "At each implementer fix round's start ork writes the worktree to a git tree with a temporary index (git add -A, git write-tree) and records the tree id per round; the gate and reviewer get a second overlay per changed file from that tree",
      "tradeoffs": "No worktree change, git objects only; size M; unreferenced objects can be pruned by git gc after the default two weeks"
    },
    {
      "label": "copy-files",
      "summary": "At each fix round's start ork copies the branch's changed files into the run dir; the round overlay points at the copies",
      "tradeoffs": "No git state; size M; disk per round; new run-dir files to prune"
    },
    {
      "label": "drop",
      "summary": "Keep merge-base overlays only; the gate reasons from the fix round's diff",
      "tradeoffs": "No cost; the S56 ambiguity stays"
    }
  ],
  "recommendation": {
    "label": "write-tree",
    "reasoning": "Reuses git as the store, adds one id per round to the record, and keeps the worktree untouched."
  },
  "decision": "write-tree",
  "rationale": "Jon chose 'Write-tree (Recommended)' for adj 1015.",
  "refs": [
    "S1421"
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

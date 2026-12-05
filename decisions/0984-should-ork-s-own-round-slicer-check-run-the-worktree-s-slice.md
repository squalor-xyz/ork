---
{
  "id": 984,
  "title": "Should ork's own round slicer check run the worktree's slicer code when the project is slicer itself?",
  "status": "decided",
  "key": "launch.slicer-self-check",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "S997: on run ork-20261203-181030-018c124d (slicer s473) the reviewer saw the round's slicer check print \"warnings\": [] while s473 step 7 adds a new warning, because ork runs the installed slicer (internal/slicercli/write.go, Client.Check: slicer check --json --root ROOT; called from internal/engine/states.go and basecheck.go). s473's own Check line already runs 'PYTHONPATH=src python3 -m slicer check', which ork's slice checks run in the worktree, so the worktree code is exercised there. Running worktree slicer code for ork's tracking check would let a broken slicer branch break ork's own tracking reads.",
  "options": [
    {
      "label": "keep-installed",
      "summary": "No engine change; ork's tracking check stays on the installed slicer (the contract ork pins); retire S997 and rely on the slice's PYTHONPATH=src Check lines, and the reviewer brief for the slicer project notes which slicer the round check used",
      "tradeoffs": "No risk to ork's tracking reads; the reviewer must read the slice-check rows, not the round tracking check, for worktree behavior"
    },
    {
      "label": "project-command",
      "summary": "Add a project setting (ork projects set slicer --slicer-command 'PYTHONPATH=src python3 -m slicer') that ork uses for the round slicer check only",
      "tradeoffs": "Exercises the diff in the round check; new registry field, CLI flag and docs; a broken branch fails the round's tracking check for a reason the slice may not own"
    }
  ],
  "recommendation": {
    "label": "keep-installed",
    "reasoning": "The slice's own Check lines already run the worktree slicer, and ork's tracking check should read tracking with the installed, pinned contract."
  },
  "decision": "keep-installed",
  "rationale": "Owner chose 'Take all five (Recommended)' for adj 982-986 on 2026-12-05 11:02 ET.",
  "refs": [
    "S997"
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

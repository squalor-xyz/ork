---
{
  "id": 979,
  "title": "Should the round check run the worktree's own slicer code for the slicer project (S997, S1197)?",
  "status": "decided",
  "key": "checks.slicer-from-worktree",
  "tags": [
    "checks"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "S997 (and S1197): in slicer s473 the round check printed slicer check warnings: [] from the installed slicer, while the slice changed check.py to add a warning, so the change to slicer check itself was never exercised. Today runChecks (internal/engine/states.go) always calls the installed binary (e.Slicer.Check on the worktree, slicerCheckCommand). Running the worktree's code (PYTHONPATH=src python3 -m slicer check --json) would exercise the change but lets a broken slice decide its own tracking check. Only the slicer project is affected. Spec-ahead writer 2026-12-05 did not choose: it changes which slicer ork trusts for tracking.",
  "options": [
    {
      "label": "setting",
      "summary": "A per-project registry setting (slicer_check_command) that replaces the installed slicer for the round check's slicer check only; set it for the slicer project",
      "tradeoffs": "Exercises the slice's check change; size M with a CLI setting, state.md and guide text; a broken check.py in the slice can pass or fail its own round"
    },
    {
      "label": "both",
      "summary": "Keep the installed slicer check as the gate and also run the setting's command, logging its output beside it for the reviewer",
      "tradeoffs": "Installed slicer stays authoritative; the reviewer sees the new output; one more process per round"
    },
    {
      "label": "drop",
      "summary": "Keep the installed slicer; the slice's own unit tests cover check.py",
      "tradeoffs": "No cost; a check.py change is still shown only by its tests"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "Keeps tracking judged by a known-good slicer while making the slice's own check output visible to the reviewer, which is what s473's reviewer lacked."
  },
  "decision": "both",
  "rationale": "Jon chose 'both' for adj 979 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S997",
    "S1197"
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

---
{
  "id": 1216,
  "title": "Which copy of the slice should a role's brief take its Files section from?",
  "status": "decided",
  "key": "specs.brief-files-source",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Which copy of the slice should a role's brief take its Files section from?\nOptions:\n1. Project checkout: read the Files section from the project root when the worktree copy is older; this is the current text when the owner's answer edits are written on main.\n2. Worktree, resynced: when the answers edit Files, ork also updates the slice in the run's worktree, so the existing read stays correct.\n3. Report only: leave the source as it is and add a line to the brief that names the current Files section, with a pointer to the answers.\nRecommend: 2 - the brief and the gate keep one source of truth (the worktree) with no second read. I could not confirm where the Files edit lands, so this is a recommendation and not a finding.\nDecision key: specs.brief-files-source",
  "decision": "Worktree, resynced: when the answers edit Files, ork also updates the slice in the run's worktree, so the existing read stays correct.",
  "rationale": "Answered in ork on 2026-12-15: Which copy of the slice should a role's brief take its Files section from? (S1816)",
  "refs": [
    "S1816"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

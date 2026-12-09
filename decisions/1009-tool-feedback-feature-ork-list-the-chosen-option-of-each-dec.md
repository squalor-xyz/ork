---
{
  "id": 1009,
  "title": "Tool feedback (feature, ork): list the chosen option of each decided record in the Cited decisions lines, not only its s",
  "status": "rejected",
  "key": "tool-feedback.ork-db049665",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: list the chosen option of each decided record in the Cited decisions lines, not only its status\nRole: spec-check\nSpec check: S1405\nProject: ork\nItem: S1405\nEvidence: the S1405 spec has steps that depend on which option adj 1008 decided; Cited decisions shows only \"(key roles.local-api-timeout, decided)\" and the role may not run adj show for a listed key",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "rationale": "Standing delegation (routine tool-feedback ask), session 75648398, 2026-12-05. Duplicate of adj 1000/1001; S1390 (landed 2026-12-05) already shows each decided key's chosen option in the Cited decisions lines.",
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
      "event": "reject"
    }
  ]
}
---

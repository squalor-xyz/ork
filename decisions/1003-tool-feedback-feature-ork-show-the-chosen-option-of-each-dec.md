---
{
  "id": 1003,
  "title": "Tool feedback (feature, ork): show the chosen option of each decided key in the brief's Cited decisions lines and in ork",
  "status": "decided",
  "key": "tool-feedback.ork-13b7ede2",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-05 ~22:25 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: show the chosen option of each decided key in the brief's Cited decisions lines and in ork api spec, so a spec written for one option can be checked against the decision\nRole: spec-check\nSpec check: S1364\nProject: ork\nItem: S1364\nEvidence: ork api spec S1364 printed \"adj 998 (key roles.local-shell-write-deny, decided)\" with no chosen option, and the spec says steps 3-4 change if the decision is not deny-at-once",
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
  "decision": "drop",
  "rationale": "Jon chose 'Drop (Recommended)': S1390 (adj 1001) already shows each decided key's chosen option in the brief's Cited decisions lines, so a slice would duplicate it.",
  "refs": [
    "S1364"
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

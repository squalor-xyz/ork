---
{
  "id": 1038,
  "title": "Tool feedback (feature, ork): let `ork api outline` read .js files, since specs cite functions in dashboard.js",
  "status": "decided",
  "key": "tool-feedback.ork-90731b80",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Proposal: let `ork api outline` read .js files, since specs cite functions in dashboard.js\nRole: spec-check\nSpec check: S1500\nProject: ork\nItem: S1500\nEvidence: `ork api outline internal/relayreport/dashboard.js` exited 2 with \"outline reads a .go, .py or .md file\"",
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
  "decision": "file",
  "rationale": "Routine tool-feedback ask; taken on the owner's standing instruction to take recommendations on routine owner questions (wave tick 2026-12-07).",
  "refs": [
    "S1500"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

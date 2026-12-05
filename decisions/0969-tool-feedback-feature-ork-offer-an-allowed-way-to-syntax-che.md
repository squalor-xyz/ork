---
{
  "id": 969,
  "title": "Tool feedback (feature, ork): offer an allowed way to syntax-check embedded JavaScript (for example a node --check entry",
  "status": "open",
  "key": "tool-feedback.ork-4f2ccac7",
  "created": "2026-12-05",
  "context": "Proposal: offer an allowed way to syntax-check embedded JavaScript (for example a node --check entry when node is on PATH) so dashboard script edits are not reviewed by eye only\nRole: implementer\nRun: ork-20261205-090122-db6e561c\nProject: ork\nItem: S1210\nEvidence: S1210 adds 308 lines to internal/relayreport/dashboard.js; no allowed command can parse it, and Go tests only check strings in it.",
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
  "refs": [
    "S1210"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---

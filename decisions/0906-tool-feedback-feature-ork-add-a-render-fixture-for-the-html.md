---
{
  "id": 906,
  "title": "Tool feedback (feature, ork): add a render fixture for the HTML relay report page (for example the page with scripts and",
  "status": "decided",
  "key": "tool-feedback.ork-3358f00f",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: add a render fixture for the HTML relay report page (for example the page with scripts and styles removed, as plain text) so the UI pass can check a page view without a browser\nRole: ui\nRun: ork-20261203-131531-719a691e\nProject: ork\nItem: S915\nEvidence: S915 Check asks for 390 px and 1200 px browser checks; no command on the allowlist can render report.html, so the UI pass and the implementer both left it unverified",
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
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: routine calls take the recommendation): took the recommendation",
  "refs": [
    "S915"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

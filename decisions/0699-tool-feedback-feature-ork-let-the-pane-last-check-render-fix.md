---
{
  "id": 699,
  "title": "Tool feedback (feature, ork): let the pane-last-check render fixture take a long-command variant so the clip behaviour s",
  "status": "decided",
  "key": "tool-feedback.ork-788324a8",
  "decided_by": "Jon Robbins",
  "via": "session 8d711f67, 2026-11-29, interactive question",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Proposal: let the pane-last-check render fixture take a long-command variant so the clip behaviour shows at 80x24\nRole: ui\nRun: ork-20261129-172237-02afc5a1\nProject: ork\nItem: S325\nEvidence: the fixture command is exactly 56 columns, filling the 80x24 pane body, so a cut only shows at a narrower size",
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
  "rationale": "Jon chose \"File\" for the long-command fixture variant",
  "refs": [
    "S325"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 873,
  "title": "Tool feedback (feature, ork): For a product file whose base version changes a signature, add a base overlay that turns o",
  "status": "open",
  "key": "tool-feedback.ork-bb27cf2a",
  "created": "2026-12-02",
  "context": "Proposal: For a product file whose base version changes a signature, add a base overlay that turns off only the new behavior, so a revert check shows a behavior failure and not only a build failure\nRole: reviewer\nRun: ork-20261202-151931-5f77dba4\nProject: ork\nItem: S781\nEvidence: overlay-1-product.json only failed to build (round.go:750:88 too many arguments); a hand-made `&& false` probe was needed to see the assertions fail",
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
    "S781"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    }
  ]
}
---

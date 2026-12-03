---
{
  "id": 886,
  "title": "Tool feedback (feature, ork): Base overlays could offer a \"rewrite call disabled\" overlay for wiring checks, not only fu",
  "status": "open",
  "key": "tool-feedback.ork-2a38da24",
  "created": "2026-12-02",
  "context": "Proposal: Base overlays could offer a \"rewrite call disabled\" overlay for wiring checks, not only full product reverts that fail to build\nRole: reviewer\nRun: ork-20261203-021752-b972a7cd\nProject: ork\nItem: S887\nEvidence: overlay-1-product.json only shows a build failure (undefined: rendersInTempDir), so I had to write my own probe to show the brief tests are red when the rewrite call is turned off",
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
    "S887"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    }
  ]
}
---

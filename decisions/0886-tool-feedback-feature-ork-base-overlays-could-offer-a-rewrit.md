---
{
  "id": 886,
  "title": "Tool feedback (feature, ork): Base overlays could offer a \"rewrite call disabled\" overlay for wiring checks, not only fu",
  "status": "decided",
  "key": "tool-feedback.ork-2a38da24",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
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
  "decision": "file",
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file, as one combined base-overlay slice (recommended option)",
  "refs": [
    "S887"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 700,
  "title": "Tool feedback (feature, ork): add a Waves fixture with spec-check results to render_views_test.go so changes to Waves ro",
  "status": "decided",
  "key": "tool-feedback.ork-dfe386b9",
  "decided_by": "Jon Robbins",
  "via": "session 8d711f67, 2026-11-29, interactive question",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Proposal: add a Waves fixture with spec-check results to render_views_test.go so changes to Waves rows reach the render pass\nRole: gate\nRun: ork-20261129-172233-51fb6515\nProject: ork\nItem: S321\nEvidence: the UI pass report notes render_views_test.go:45-66 has no Waves fixture; S321's only rendered view is the 100x30 golden",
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
  "rationale": "Jon chose \"File one, drop dup\": duplicate of adj 697",
  "refs": [
    "S321"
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

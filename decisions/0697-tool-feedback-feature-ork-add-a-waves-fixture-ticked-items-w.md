---
{
  "id": 697,
  "title": "Tool feedback (feature, ork): add a waves fixture (ticked items with spec-check results) to render_views_test.go so Wave",
  "status": "decided",
  "key": "tool-feedback.ork-0f59a74d",
  "decided_by": "Jon Robbins",
  "via": "session 8d711f67, 2026-11-29, interactive question",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Proposal: add a waves fixture (ticked items with spec-check results) to render_views_test.go so Waves-screen changes reach the approval card\nRole: ui\nRun: ork-20261129-172233-51fb6515\nProject: ork\nItem: S321\nEvidence: render_views_test.go:45-66 has no Waves fixture; S321 changes only the Waves row and statuses, and none of the 15 default renders show them",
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
  "rationale": "Jon chose \"File one, drop dup\": file #697 as a slice",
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

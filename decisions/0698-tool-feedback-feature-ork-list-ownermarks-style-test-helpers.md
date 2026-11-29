---
{
  "id": 698,
  "title": "Tool feedback (feature, ork): list ownerMarks-style test helpers the slice adds in Base overlays so a probe can reuse th",
  "status": "decided",
  "key": "tool-feedback.ork-4272ed8c",
  "decided_by": "Jon Robbins",
  "via": "session 8d711f67, 2026-11-29, interactive question",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Proposal: list ownerMarks-style test helpers the slice adds in Base overlays so a probe can reuse them without reading the diff\nRole: reviewer\nRun: ork-20261129-172235-f1a547d1\nProject: ork\nItem: S322\nEvidence: my probe reused vendorModel and ownerMarks from vendors_test.go:24,135",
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
  "rationale": "Jon chose \"File\" for listing test helpers in Base overlays",
  "refs": [
    "S322"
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

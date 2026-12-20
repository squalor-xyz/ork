---
{
  "id": 1334,
  "title": "Tool feedback (feature, ork): For a delete-and-move slice, skip the per-file Base overlays for files whose Go changes ar",
  "status": "decided",
  "key": "tool-feedback.ork-43d7b87f",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-19",
  "decided_at": "2026-12-20",
  "context": "Proposal: For a delete-and-move slice, skip the per-file Base overlays for files whose Go changes are only comments\nRole: reviewer\nRun: ork-20261220-044747-c5bb303f\nProject: slicer-go\nItem: S123\nEvidence: all four overlays for texts.go, commands.go, doc.go and parser.go were comment or string edits, and each package passed in full, as expected",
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
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "history": [
    {
      "date": "2026-12-19",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

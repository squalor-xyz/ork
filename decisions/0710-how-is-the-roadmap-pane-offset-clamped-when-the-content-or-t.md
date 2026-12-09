---
{
  "id": 710,
  "title": "How is the Roadmap pane offset clamped when the content or the height changes?",
  "status": "decided",
  "key": "ui.pane-offset-clamp",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S190 note: clamp the pane offset when content or height changes.",
  "options": [
    {
      "label": "update-and-draw",
      "summary": "clamp helper on load and resize; the draw keeps its clamp as a guard"
    },
    {
      "label": "update-only",
      "summary": "clamp on load and resize; the draw clamps nothing"
    },
    {
      "label": "draw-only",
      "summary": "keep the draw clamp; document it"
    }
  ],
  "recommendation": {
    "label": "update-and-draw",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "update-and-draw",
  "rationale": "Owner chose 'Update + draw' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S252"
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

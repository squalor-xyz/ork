---
{
  "id": 741,
  "title": "What makes the Base overlays section say the running binary predates the slice's own overlay change?",
  "status": "decided",
  "key": "review.base-overlays-slice-change-note",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S702: the running binary may predate a slice's own Base overlays change.",
  "options": [
    {
      "label": "overlay-file",
      "summary": "show the note when the slice changes internal/engine/baseoverlay.go"
    },
    {
      "label": "any-engine",
      "summary": "any change under internal/engine"
    },
    {
      "label": "drop",
      "summary": "file nothing"
    }
  ],
  "recommendation": {
    "label": "overlay-file",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "overlay-file",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S702"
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

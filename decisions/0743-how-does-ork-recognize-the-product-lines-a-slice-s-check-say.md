---
{
  "id": 743,
  "title": "How does ork recognize the product lines a slice's Check says to delete?",
  "status": "decided",
  "key": "roles.mutation-overlay-source",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S697: suggest a ready mutation overlay when every changed Go file is a test file.",
  "options": [
    {
      "label": "prose-pattern",
      "summary": "a Check entry with delete and an anchored non-test PATH.go:N[-M]"
    },
    {
      "label": "marker-line",
      "summary": "a fixed Mutation: delete PATH.go:N-M line"
    },
    {
      "label": "files-section",
      "summary": "anchors from Files entries marked deleted"
    }
  ],
  "recommendation": {
    "label": "prose-pattern",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "prose-pattern",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S697"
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

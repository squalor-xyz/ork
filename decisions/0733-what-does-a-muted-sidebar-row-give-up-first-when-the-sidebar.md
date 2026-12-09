---
{
  "id": 733,
  "title": "What does a muted sidebar row give up first when the sidebar is too narrow for name, badge and cue?",
  "status": "decided",
  "key": "ui.sidebar-narrow-row",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S688: the muted m is cut first on a no slicer or removed row below about 48 columns.",
  "options": [
    {
      "label": "name-first",
      "summary": "cut the name with no ellipsis, keep the badge and the m; cut the badge only when it alone exceeds the row"
    },
    {
      "label": "badge-space-first",
      "summary": "drop the badge's leading space first"
    },
    {
      "label": "short-badge",
      "summary": "show a short badge when the full one does not fit"
    }
  ],
  "recommendation": {
    "label": "name-first",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "name-first",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S688"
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

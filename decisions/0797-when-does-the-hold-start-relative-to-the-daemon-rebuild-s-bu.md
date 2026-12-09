---
{
  "id": 797,
  "title": "When does the hold start relative to the daemon rebuild's build?",
  "status": "superseded",
  "key": "selfhost.rebuild-hold-timing",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S777: runs wait while the daemon drains and then builds.",
  "options": [
    {
      "label": "build-first",
      "summary": "build as soon as the daemon is behind main, set the hold only after the build passes, gate landings against the build"
    },
    {
      "label": "build-during-drain",
      "summary": "hold at once and build while roles drain"
    },
    {
      "label": "keep-order",
      "summary": "docs only"
    }
  ],
  "recommendation": {
    "label": "build-first",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "build-first",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "superseded_by": 1103,
  "refs": [
    "S777"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    },
    {
      "date": "2026-12-09",
      "event": "supersede",
      "note": "by 1103"
    }
  ]
}
---

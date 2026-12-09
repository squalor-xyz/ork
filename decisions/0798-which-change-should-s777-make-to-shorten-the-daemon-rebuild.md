---
{
  "id": 798,
  "title": "Which change should S777 make to shorten the daemon rebuild wait?",
  "status": "superseded",
  "key": "selfhost.rebuild-hold-after-build",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S777; same choice as adj 797 (selfhost.rebuild-hold-timing).",
  "options": [
    {
      "label": "build-first",
      "summary": "build while roles run, then hold and drain"
    },
    {
      "label": "run-on",
      "summary": "no hold (conflicts with adj 464)"
    },
    {
      "label": "no-change",
      "summary": "drop the slice"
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

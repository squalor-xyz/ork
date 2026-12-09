---
{
  "id": 761,
  "title": "How does S721 shorten the wait for a daemon rebuild after a landing?",
  "status": "decided",
  "key": "selfhost.rebuild-skip-inert",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S721: new roles wait 5-10 minutes for the rebuild drain after landings (adj 464 drain).",
  "options": [
    {
      "label": "skip-inert",
      "summary": "no drain when every changed file is a test, doc, decision, landed-changed, .slicer or testdata file or root *.md; embedded files are not inert"
    },
    {
      "label": "build-first",
      "summary": "build in the background, hold only for the swap"
    },
    {
      "label": "both",
      "summary": "skip inert and build first"
    },
    {
      "label": "brief-hold",
      "summary": "start held roles on the old build after a time limit"
    }
  ],
  "recommendation": {
    "label": "skip-inert",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "skip-inert",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S721"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

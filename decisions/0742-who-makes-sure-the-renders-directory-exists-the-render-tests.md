---
{
  "id": 742,
  "title": "Who makes sure the -renders directory exists: the render tests, or the brief?",
  "status": "decided",
  "key": "ui.renders-dir-create",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S700: a -renders path that does not exist fails the render tests.",
  "options": [
    {
      "label": "tests-create",
      "summary": "TestRenderCLIViews and TestRenderTUIViews MkdirAll the directory"
    },
    {
      "label": "brief-says",
      "summary": "the UI brief says it must exist"
    },
    {
      "label": "both",
      "summary": "tests create it and the brief says so"
    }
  ],
  "recommendation": {
    "label": "tests-create",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "tests-create",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S700"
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

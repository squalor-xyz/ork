---
{
  "id": 769,
  "title": "Where does the key-conflict guard go?",
  "status": "decided",
  "key": "adj.decide-key-conflict",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S691: a second decided record on one key (adj 675, 720) broke adj lint in four branches.",
  "options": [
    {
      "label": "both",
      "summary": "ork guard in AnswerRecord in this slice, plus an adjudicate slice for adj decide"
    },
    {
      "label": "ork-only",
      "summary": "ork guard only"
    },
    {
      "label": "adj-only",
      "summary": "adj fix only"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "both",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S691"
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

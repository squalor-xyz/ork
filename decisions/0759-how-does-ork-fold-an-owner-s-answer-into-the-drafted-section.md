---
{
  "id": 759,
  "title": "How does ork fold an owner's answer into the drafted sections?",
  "status": "decided",
  "key": "draft.answer-fold",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S730: drafts leave 'see Owner needed' placeholders after the owner answers.",
  "options": [
    {
      "label": "redraft",
      "summary": "file the answer in adj, then run the spec-draft role again with the answers in its brief"
    },
    {
      "label": "placeholders",
      "summary": "the role writes tokens that code replaces"
    },
    {
      "label": "record-only",
      "summary": "file the answer and leave the sections"
    }
  ],
  "recommendation": {
    "label": "redraft",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "redraft",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "narrowed_by": [
    {
      "id": 1485,
      "scope": "an answer that takes the recommended option is applied by code, with no redraft"
    }
  ],
  "refs": [
    "S730"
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
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1485: an answer that takes the recommended option is applied by code, with no redraft"
    }
  ]
}
---

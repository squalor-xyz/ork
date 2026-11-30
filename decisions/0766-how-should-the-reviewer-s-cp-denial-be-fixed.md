---
{
  "id": 766,
  "title": "How should the reviewer's cp denial be fixed?",
  "status": "decided",
  "key": "roles.reviewer-temp-copy-2",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S697 recorded a denied two-source cp into ork's state temp dir; cause unproven (role, temp path, glob match or stale build).",
  "options": [
    {
      "label": "evidence-first",
      "summary": "read the denied command and role in the run record, then pick a brief fix or a grant change"
    },
    {
      "label": "brief-form",
      "summary": "the brief names the exact form"
    },
    {
      "label": "widen",
      "summary": "admit a destination under the temp dir"
    },
    {
      "label": "fold",
      "summary": "close duplicates and decide once"
    }
  ],
  "recommendation": {
    "label": "evidence-first",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "evidence-first",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S714"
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

---
{
  "id": 778,
  "title": "How does ork remember which feedback-log entries it has triaged?",
  "status": "superseded",
  "key": "feedback.triage-state",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S726: bring each tool's feedback log into ork's triage.",
  "options": [
    {
      "label": "adj-records",
      "summary": "an entry is triaged once the target's adj holds a record with its key; no new ork file"
    },
    {
      "label": "state-file",
      "summary": "ork keeps its own list of triaged keys"
    }
  ],
  "recommendation": {
    "label": "adj-records",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "adj-records",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "superseded_by": 1315,
  "refs": [
    "S726"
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
      "date": "2026-12-20",
      "event": "supersede",
      "note": "by 1315"
    }
  ]
}
---

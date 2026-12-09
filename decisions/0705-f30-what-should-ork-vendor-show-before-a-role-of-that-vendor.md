---
{
  "id": 705,
  "title": "F30: what should ork vendor show before a role of that vendor has failed?",
  "status": "decided",
  "key": "vendor.out-until-before-failure",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "The out end time is learned only from a failed role.",
  "options": [
    {
      "label": "text-only",
      "summary": "vendor list prints none out plus a line that the end time is learned on failure and ork vendor out NAME --until TIME sets it; docs say the same"
    },
    {
      "label": "persist",
      "summary": "keep a reported reset time and list vendors with a recorded limit"
    },
    {
      "label": "probe",
      "summary": "probe each vendor's limit at daemon start and on vendor list"
    },
    {
      "label": "leave",
      "summary": "close F30 with no change"
    }
  ],
  "recommendation": {
    "label": "text-only",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "text-only",
  "rationale": "Owner chose 'Text only' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S252"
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

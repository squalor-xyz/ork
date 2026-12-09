---
{
  "id": 1026,
  "title": "How should ork offer a wiring-only revert when the base call lacks a parameter the slice added?",
  "status": "decided",
  "key": "baseoverlay.wiring-revert",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "zero-args",
      "summary": "ork passes each added parameter's zero value in a copy of the base file, vets it and lists the command"
    },
    {
      "label": "report-replacement",
      "summary": "the implementer reports replacement lines in a new Mutation shape and ork turns them into overlays"
    },
    {
      "label": "drop",
      "summary": "no new overlay; the slice is retired"
    }
  ],
  "recommendation": {
    "label": "zero-args",
    "reasoning": "built by code with no new report format"
  },
  "decision": "zero-args",
  "rationale": "Standing delegation (routine spec-ahead question, take the recommendation), session 75648398, 2026-12-06.",
  "refs": [
    "S1064"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

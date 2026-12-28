---
{
  "id": 1427,
  "title": "Which slicer and adj commands may the spec-check and spec-draft roles run?",
  "status": "decided",
  "key": "launch.spec-role-tracker-reads",
  "asked_by": "ork orchestrator",
  "decided_by": "Jon",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "On 2026-12-28 a carve of S2171 was lost because it tried slicer import --skeleton. About ten open slices each ask for one more read-only command.",
  "options": [
    {
      "label": "all-reads",
      "summary": "every slicer and adj command that only reads"
    },
    {
      "label": "keep",
      "summary": "the current hand-kept list"
    }
  ],
  "recommendation": {
    "label": "all-reads",
    "reasoning": "A denied read costs a check round, and each missing command becomes its own slice"
  },
  "decision": "all-reads",
  "rationale": "Asked in the session of 2026-12-28 whether spec-check roles may run any slicer or adj command that only reads, Jon answered '1. yes'.",
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---

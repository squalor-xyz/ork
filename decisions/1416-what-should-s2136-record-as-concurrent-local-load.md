---
{
  "id": 1416,
  "title": "What should S2136 record as concurrent local load?",
  "status": "decided",
  "key": "metrics.local-concurrency",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Question: What should S2136 record as concurrent local load?\nThe title and R1 of the review say \"local roles running at the time\", but the spec stores local slots held. A local-primary run keeps its slot during cloud review and gate rounds, pauses and approval waits, so 2 slots can mean only one local process. S2139 would free the slot in pauses and approval waits, but not during cloud rounds.\nOptions:\n1. running: count the local vendor processes running when the round starts, this one included, with a new counter; record and print it as local roles\n2. slots: keep `HeldLocal` as written, labelled local slots\n3. both: record and print both numbers\nRecommend: 1 - the data is meant to decide the concurrency cap, and idle reservations would distort it\nDecision key: metrics.local-concurrency",
  "options": [
    {
      "label": "running",
      "summary": "count the local vendor processes running when the round starts, this one included, with a new counter; record and print it as local roles"
    },
    {
      "label": "slots",
      "summary": "keep `HeldLocal` as written, labelled local slots"
    },
    {
      "label": "both",
      "summary": "record and print both numbers"
    }
  ],
  "recommendation": {
    "label": "running",
    "reasoning": "the data is meant to decide the concurrency cap, and idle reservations would distort it"
  },
  "decision": "running",
  "rationale": "The data decides the local concurrency cap, and idle slot reservations would distort it. Recommendation taken by the orchestrator under Jon's standing delegation, session of 2026-12-27.",
  "refs": [
    "S2136"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---

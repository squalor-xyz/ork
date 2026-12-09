---
{
  "id": 1098,
  "title": "After a one-finding fix round ork goes to the gate, not back to the reviewer, so how are the other findings handled?",
  "status": "decided",
  "key": "roles.local-fix-rounds-rest",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Question: After a one-finding fix round ork goes to the gate, not back to the reviewer, so how are the other findings handled?\nOptions:\n1. re-review: after a one-finding fix round, green checks go back to review (reviewer, plus UI pass when it applies); add this change and a test to the slice\n2. queue: ork keeps the remaining findings and sends the next after each green fix round, then gates; add the queue and its tests to the slice\n3. gate-catches: keep today's routing; the gate checks the earlier findings and any gate FAIL goes back whole; drop the \"reviewer reviews again\" line\nRecommend: 1 - it makes the spec's premise and brief line true without storing a queue\nDecision key: roles.local-fix-rounds-rest",
  "decision": "re-review: after a one-finding fix round, green checks go back to review (reviewer, plus UI pass when it applies); add this change and a test to the slice",
  "rationale": "Answered in ork on 2026-12-09: After a one-finding fix round ork goes to the gate, not back to the reviewer, so how are the other findings handled? (S1226)",
  "refs": [
    "S1226"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

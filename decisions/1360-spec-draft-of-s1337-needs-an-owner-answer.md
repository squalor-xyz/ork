---
{
  "id": 1360,
  "title": "Spec draft of S1337 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1337-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How should Unreached changes treat older tests that reach a listed range through another path?\nOptions:\n1. Wording only: keep running only the slice's tests. Reword the intro and the range line to say that older tests reaching the range by any path, not just a direct call, are not counted.\n2. Run older tests too: also run the package's older tests with coverage and drop or mark any range one of them reaches. This is accurate, but it is slower and runs more tests, so it needs a timeout and a cost decision.\n3. Transitive older caller: extend `olderCaller` to follow same-package calls to a test, so indirect paths get the \"may reach it\" hint. It is static and still approximate.\nRecommend: 1 - the title offers it as an alternative, it is the smallest change, and the existing S1741 hint already covers the common direct-call case.\nDecision key: review.unreached-older-tests",
  "decision": "1 wording only",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1337"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

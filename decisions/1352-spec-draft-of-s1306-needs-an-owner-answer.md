---
{
  "id": 1352,
  "title": "Spec draft of S1306 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1306-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: S1306 cannot be reproduced from the code; what should the slice do\nOptions:\n1. Reproduce first: the implementer writes the test, finds the path that reads 12, fixes only that, and notes it if the test already passes.\n2. Close as cannot reproduce: no code reads \"decided record 12\", so close the slice and refile when the spec check shows it again with the exact text.\nRecommend: 1 - the spec-check evidence is real output, and a failing test settles the cause cheaply.\nDecision key: spec.fixture-record-number",
  "decision": "1 reproduce first",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1306"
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

---
{
  "id": 1199,
  "title": "Spec draft of S1808 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1808-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How does the implementer get real test results that its sandbox cannot produce?\nOptions:\n1. Ork-run request: the implementer asks ork, through a request ork provides, to run a named filtered test outside the sandbox, and gets the result back in the same round or the next.\n2. Relax sandbox: grant the implementer's sandbox the local socket access that VSTest needs, so it runs the tests itself.\n3. Brief only: no new mechanism; the brief tells the implementer to rely on the round-check log. The log would be given to it at the start of the next round, which the brief already does for other roles.\nRecommend: 1 - it gives real results without widening the sandbox, and it matches prism S88's request for a named probe run through ork's check runner.\nDecision key: roles.implementer-test-access",
  "decision": "roles.implementer-test-access: 1 (ork-run request)",
  "rationale": "Jon in session 2026-12-15 chose 'Ork-run request (Recommended)' for S1808.",
  "refs": [
    "S1808"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1212,
  "title": "How does the implementer get a test-capable run when its sandbox blocks sockets?",
  "status": "decided",
  "key": "roles.implementer-test-run",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How does the implementer get a test-capable run when its sandbox blocks sockets?\nOptions:\n1. Ask ork to run a named test: the implementer files a request (a command or a file) naming a filtered test. ork runs it outside the sandbox and returns the result in the next brief section. This is a new request channel, an interface change.\n2. Loosen the implementer sandbox: allow the sandbox to bind local sockets, so the implementer runs tests itself. This is a security change and depends on the vendor sandbox supporting it.\n3. Run the round check mid-round: let the implementer trigger ork's existing round check on demand, with an optional test filter, and get its log back.\n4. Brief text only: keep the current behavior. Tell the implementer to use the earlier-round counts and ork's round check as evidence, and drop the spike case.\nRecommend: 3 - it reuses the runner that already works outside the sandbox and adds no sandbox weakening.\nDecision key: roles.implementer-test-run",
  "decision": "Ask ork to run a named test: the implementer files a request (a command or a file) naming a filtered test. ork runs it outside the sandbox and returns the result in the next brief section. This is a new request channel, an interface change.",
  "rationale": "Answered in ork on 2026-12-15: How does the implementer get a test-capable run when its sandbox blocks sockets? (S1808)",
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

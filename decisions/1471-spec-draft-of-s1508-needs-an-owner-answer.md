---
{
  "id": 1471,
  "title": "Spec draft of S1508 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1508-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: S1508 is already covered by landed work; retire it?\nThe three focused tests named in Check pass on the main checkout. I did not run the closing commands (full tests, vet, gofmt, slicer check, adj lint). The sections above describe a verify-only slice, in case you keep it.\nOptions:\n1. Retire: retire S1508 as covered by S1110, S1593 and S1487, with no run\n2. Verify only: keep the sections above and run a slice that changes no files\n3. Re-scope: keep S1508 open for a specific case that still fails, which you name\nRecommend: 1 - the reported case is handled, and a run with no file changes adds nothing",
  "decision": "Retire: S1508 is covered by S1110, S1593 and S1487",
  "rationale": "The reported case is handled, and a run with no file changes adds nothing (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S1508"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

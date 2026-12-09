---
{
  "id": 1114,
  "title": "Fix the auto.pass loop-stop race now, or in its own slice?",
  "status": "decided",
  "key": "daemon.auto-pass-stop",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "The `autoLoop` race blocks the loop-stop test. The fix is production code, so it is outside this test-only slice.\n\nQuestion: Fix the auto.pass loop-stop race now, or in its own slice?\nOptions:\n1. FOLLOW-UP: file a fix slice that makes `autoLoop` check its context before taking a request, then land `TestAutoPassNowWhenTheLoopStops` with it\n2. INLINE: fix `auto.go` inside S1683 and land all three tests (leaves the test-only scope)\n3. DROP: land the two tests only and never test the loop-stop path\nRecommend: 1 - keeps the production change in its own reviewed slice; S1683 stays test-only as briefed.\nDecision key: daemon.auto-pass-stop",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-09: Fix the auto.pass loop-stop race now, or in its own slice?",
  "refs": [
    "S1683"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1074,
  "title": "Should a retry at a rounds pause keep the escalated implementer row? CONFIRMED by my probe with rows codex then claude, the default round limit, every gate FAIL and plain retries: the implementer ran codex, codex, claude, then codex for all six later rounds. The run paused at rounds 3, 5, 7 and 9 with 9 FAILs and never stopped. The cause is `ChainFrom` at `internal/engine/engine.go:1005` (adj 244), which conflicts with \"never down\" (adj 1059) and the last-row stop (adj 1058). With default grants a four-row piece lineup never reaches sonnet, and a local-first slice goes back to local.",
  "status": "decided",
  "key": "engine.gate-fail-escalation-retry",
  "asked_by": "Claude",
  "decided_by": "Claude",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Question: Should a retry at a rounds pause keep the escalated implementer row? CONFIRMED by my probe with rows codex then claude, the default round limit, every gate FAIL and plain retries: the implementer ran codex, codex, claude, then codex for all six later rounds. The run paused at rounds 3, 5, 7 and 9 with 9 FAILs and never stopped. The cause is `ChainFrom` at `internal/engine/engine.go:1005` (adj 244), which conflicts with \"never down\" (adj 1059) and the last-row stop (adj 1058). With default grants a four-row piece lineup never reaches sonnet, and a local-first slice goes back to local.\nOptions:\n1. keep-escalation: a rounds-pause retry still forgets vendor fallbacks but never starts below the row that gate FAILs reached, and keeps that row's FAIL count\n2. restart: keep adj 244 as it is; every rounds-pause retry starts again at row 0 with a fresh count\nRecommend: 1 - adj 244 was about returning to a vendor that is back, not about retrying a row whose work failed its gate twice",
  "decision": "Yes: a retry at a rounds pause keeps the escalated implementer row and never goes back down (adj 1059, adj 1058). Fix ChainFrom so a retry resumes from the current row, not the chain start; add the probe as a test.",
  "rationale": "Answered in ork on 2026-12-08: Should a retry at a rounds pause keep the escalated implementer row? CONFIRMED by my probe with rows codex then claude, the default round limit, every gate FAIL and plain retries: the implementer ran codex, codex, claude, then codex for all six later rounds. The run paused at rounds 3, 5, 7 and 9 with 9 FAILs and never stopped. The cause is `ChainFrom` at `internal/engine/engine.go:1005` (adj 244), which conflicts with \"never down\" (adj 1059) and the last-row stop (adj 1058). With default grants a four-row piece lineup never reaches sonnet, and a local-first slice goes back to local.",
  "refs": [
    "S1530"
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

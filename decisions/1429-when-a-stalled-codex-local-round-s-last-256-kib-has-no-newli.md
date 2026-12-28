---
{
  "id": 1429,
  "title": "When a stalled codex-local round's last 256 KiB has no newline, keep nothing or keep the raw tail?",
  "status": "decided",
  "key": "runs.exit-log-event-cut",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Question: When a stalled codex-local round's last 256 KiB has no newline, keep nothing or keep the raw tail?\nOptions:\n1. [keep] Keep nothing: the exit log holds no events for that round (current build, literal reading of \"cut at a line start\").\n2. [change] Raw tail: keep the raw last 256 KiB, not line-aligned, when the window has no newline.\nRecommend: 2 - one JSON event over 256 KiB is the likeliest carrier of the stall's evidence, and an unaligned cut still reads.\nDecision key: runs.exit-log-event-cut",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-28: When a stalled codex-local round's last 256 KiB has no newline, keep nothing or keep the raw tail?",
  "refs": [
    "S2137"
  ],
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

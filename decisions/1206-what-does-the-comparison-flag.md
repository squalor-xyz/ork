---
{
  "id": 1206,
  "title": "What does the comparison flag?",
  "status": "decided",
  "key": "review.check-log-compare-method",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: What does the comparison flag?\nOptions:\n1. Identical log: the round log hashes the same as the base round's log (reuses `LogSHA256`).\n2. Same noise lines: lines matching a pattern (such as \"Skipped\") appear in both logs with similar counts.\n3. Line-set diff: list the lines that appear in both logs after removing timestamps and durations.\nRecommend: 3 - a whole-log hash differs on timing alone, and a fixed pattern fits only one project.\nDecision key: review.check-log-compare-method",
  "decision": "Line-set diff: list the lines that appear in both logs after removing timestamps and durations.",
  "rationale": "Answered in ork on 2026-12-15: What does the comparison flag? (S1809)",
  "refs": [
    "S1809"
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

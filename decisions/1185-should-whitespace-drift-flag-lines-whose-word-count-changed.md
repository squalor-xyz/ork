---
{
  "id": 1185,
  "title": "Should whitespace drift flag lines whose word count changed?",
  "status": "decided",
  "key": "engine.whitespace-drift-rule",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Question: Should whitespace drift flag lines whose word count changed?\nOptions:\n1. as-specced: keep the skeleton comparison, so any change in word count is flagged\n2. same-count: flag only when whitespace-run counts match but the spacing differs\n3. token-align: diff the token sequences and flag spacing changes between tokens both lines keep\nRecommend: 3 - keeps the motivating `{a}, {b}` -> `{c},{b}` case and drops the noise from added words, which my probe test showed\nDecision key: engine.whitespace-drift-rule",
  "decision": "3",
  "rationale": "Answered in ork on 2026-12-14: Should whitespace drift flag lines whose word count changed?",
  "refs": [
    "S1817"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---

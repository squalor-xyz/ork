---
{
  "id": 855,
  "title": "How should usage stats count legacy untagged fix prose?",
  "status": "decided",
  "key": "stats.untagged-fixes",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Question: How should usage stats count legacy untagged fix prose?\nOptions:\n1. Report fallback: Count fix tags separately, and count a nonempty fix body as one only when it has no fix tags; this is the current proposed implementation.\n2. Individual findings: Count each untagged list item or paragraph alongside tagged fixes; this requires additional parsing and tests.\nRecommend: 2 - Counting individual findings avoids combining several separate fixes into one.\nDecision key: stats.untagged-fixes",
  "decision": "2 - Individual findings: count each untagged list item or paragraph alongside tagged fixes (taking the recommendation, Jon's standing delegation)",
  "rationale": "Answered in ork on 2026-12-02: How should usage stats count legacy untagged fix prose?",
  "refs": [
    "S386"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

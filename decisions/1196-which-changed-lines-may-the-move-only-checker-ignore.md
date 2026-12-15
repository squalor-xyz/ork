---
{
  "id": 1196,
  "title": "Which changed lines may the move-only checker ignore?",
  "status": "decided",
  "key": "move-check.line-match",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Which changed lines may the move-only checker ignore?\nOptions:\n1. none: every removed and added line must match exactly, so new package, import and license lines of a split file are listed for the reviewer to judge.\n2. blank: blank lines are left out; all other lines must match exactly.\n3. boilerplate: blank lines, package clauses, import lines and license headers are left out.\nRecommend: 1 - it proves a verbatim move and can never hide a real change.\nDecision key: move-check.line-match",
  "decision": "none: every removed and added line must match exactly, so new package, import and license lines of a split file are listed for the reviewer to judge.",
  "rationale": "Answered in ork on 2026-12-15: Which changed lines may the move-only checker ignore? (S1803)",
  "refs": [
    "S1803"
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

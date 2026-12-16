---
{
  "id": 1255,
  "title": "Should a tracking-only wake push get a CI watch? While main is red, filing a failure causes the next failure to be filed.",
  "status": "decided",
  "key": "ci.watch-tracking-push",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: Should a tracking-only wake push get a CI watch? While main is red, filing a failure causes the next failure to be filed.\nOptions:\n1. skip-tracking-only: start no watch when the pushed commits change only `.slicer/` files\n2. one-per-workflow: while a CI item for that workflow is open, add a note to it instead of filing a new item\n3. per-run-id: file one item per failed run id, as decided on 2026-12-15\nRecommend: 1 - it breaks the loop and keeps one item per failed run id for every push that changes code",
  "decision": "skip-tracking-only: start no watch when the pushed commits change only `.slicer/` files",
  "rationale": "Answered in ork on 2026-12-16: Should a tracking-only wake push get a CI watch? While main is red, filing a failure causes the next failure to be filed.",
  "refs": [
    "S1900"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

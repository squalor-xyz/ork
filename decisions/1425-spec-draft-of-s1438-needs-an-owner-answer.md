---
{
  "id": 1425,
  "title": "Spec draft of S1438 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1438-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-27",
  "context": "Question: Which files should the repeated-comment check read?\nOptions:\n1. go-only: `.go` files with `//` line comments, matching the reported case.\n2. line-comments: also `.cs`, `.js` and `.ts` with `//`, and `.py` and `.sh` with `#`, so projects in other languages get the check.\nRecommend: 2 - the check is plain line matching and advisory, so covering more languages costs only a small extension table.\nDecision key: review.repeated-comment-files",
  "refs": [
    "S1438"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    }
  ]
}
---

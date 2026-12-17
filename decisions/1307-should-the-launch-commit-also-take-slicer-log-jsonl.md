---
{
  "id": 1307,
  "title": "Should the launch commit also take .slicer/log.jsonl?",
  "status": "decided",
  "key": "launch.tracking-log",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: Should the launch commit also take .slicer/log.jsonl?\nContext: The log stayed uncommitted in the observed case. It is not an input to the roadmap renders, and it holds other items' events too.\nOptions:\n1. leave: keep the log out; the landing's tracking commit takes it as a shared file when the slice changes it\n2. take: commit the log whenever the launch commits the index\nRecommend: 1 - the stale renders do not depend on it, and it keeps the launch commit narrow (adj 295).\nDecision key: launch.tracking-log",
  "decision": "leave: keep the log out; the landing's tracking commit takes it as a shared file when the slice changes it",
  "rationale": "Answered in ork on 2026-12-17: Should the launch commit also take .slicer/log.jsonl? (S2077)",
  "refs": [
    "S2077"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

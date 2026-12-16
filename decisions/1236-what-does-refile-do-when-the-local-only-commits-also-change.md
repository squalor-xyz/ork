---
{
  "id": 1236,
  "title": "What does refile do when the local-only commits also change code or other non-tracking files?",
  "status": "decided",
  "key": "filing.refile-local-commits",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: What does refile do when the local-only commits also change code or other non-tracking files?\nOptions:\n1. refuse: change nothing and name the commits, so the owner pushes or moves them first\n2. replay: cherry-pick the non-tracking commits onto origin, and refuse if one conflicts or mixes code with tracking files\nRecommend: 1 - it cannot lose or reorder code, and the clashes described in this slice came from tracking filings.\nDecision key: filing.refile-local-commits",
  "decision": "refuse: change nothing and name the commits, so the owner pushes or moves them first",
  "rationale": "Answered in ork on 2026-12-16: What does refile do when the local-only commits also change code or other non-tracking files? (S1821)",
  "refs": [
    "S1821"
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

---
{
  "id": 1473,
  "title": "A wake files later findings before it commits tracking files and pushes, so a dirty or unpushed checkout now blocks that filing until a later wake. Move the file step?",
  "status": "decided",
  "key": "filing.wake-order",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: A wake files later findings before it commits tracking files and pushes, so a dirty or unpushed checkout now blocks that filing until a later wake. Move the file step?\nOptions:\n1. keep-order: leave the order; the file step shows the error and files on a later wake, once the checkout is clean and pushed\n2. file-last: run the file step after the tracking commit and push, so one wake does both\nRecommend: 1 - it changes nothing else, and it clears itself on the next wake when wake_commit and push are on\nDecision key: filing.wake-order",
  "decision": "keep-order: leave the order; the file step shows the error and files on a later wake, once the checkout is clean and pushed",
  "rationale": "Answered by Claude as Jon's delegate (standing delegation for routine questions, orchestrator session 2026-12-29), taking the recommendation; ork spec draft --answer recorded it as Jon's own answer. Answered in ork on 2026-12-29: A wake files later findings before it commits tracking files and pushes, so a dirty or unpushed checkout now blocks that filing until a later wake. Move the file step? (S2100)",
  "refs": [
    "S2100"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    },
    {
      "date": "2026-12-29",
      "event": "amend",
      "note": "rationale",
      "was": {
        "rationale": "Answered in ork on 2026-12-29: A wake files later findings before it commits tracking files and pushes, so a dirty or unpushed checkout now blocks that filing until a later wake. Move the file step? (S2100)"
      }
    }
  ]
}
---

---
{
  "id": 739,
  "title": "What does the merge do when git cannot fast-forward the branch?",
  "status": "decided",
  "key": "retry.merge-main-failure",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S695 --merge-main.",
  "options": [
    {
      "label": "ff-only-refuse",
      "summary": "git merge --ff-only BASE; a git error refuses the retry and leaves the run paused"
    },
    {
      "label": "full-merge",
      "summary": "a full merge with settleMerge for conflicts"
    },
    {
      "label": "stash",
      "summary": "stash, merge, pop"
    }
  ],
  "recommendation": {
    "label": "ff-only-refuse",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "ff-only-refuse",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S695"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 738,
  "title": "How does the owner tell ork that main is fixed, so it merges main before the next checks?",
  "status": "decided",
  "key": "retry.merge-main",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S695: a fix on main does not reach a run's branch before its next checks.",
  "options": [
    {
      "label": "retry-flag",
      "summary": "ork retry RUN --merge-main on a paused run"
    },
    {
      "label": "retry-and-answer",
      "summary": "the flag on ork retry and ork answer"
    },
    {
      "label": "automatic",
      "summary": "merge main whenever a check is red and the branch is behind"
    }
  ],
  "recommendation": {
    "label": "retry-flag",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "retry-flag",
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

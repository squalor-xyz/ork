---
{
  "id": 750,
  "title": "How does S718 make spec-draft Check sections runnable as written?",
  "status": "decided",
  "key": "spec.draft-check-shape",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S718: every draft Check needed a normalizing pass.",
  "options": [
    {
      "label": "prompt-only",
      "summary": "state the Check shape and closing commands in the spec-draft prompt, with a prompt test"
    },
    {
      "label": "post-pass",
      "summary": "also rewrite the Check text in RunSpecDraft"
    },
    {
      "label": "resume-on-lint",
      "summary": "feed Check lint problems back to the role"
    }
  ],
  "recommendation": {
    "label": "prompt-only",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "prompt-only",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S718"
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

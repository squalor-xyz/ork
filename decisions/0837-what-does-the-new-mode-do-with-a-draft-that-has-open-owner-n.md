---
{
  "id": 837,
  "title": "What does the new mode do with a draft that has open Owner needed questions?",
  "status": "decided",
  "key": "cli.spec-draft-apply-questions",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "hold-the-slice",
      "summary": "Hold the slice: apply nothing, skip the spec check, print `ID QUESTION: ...`. This is what `draft.sh` does."
    },
    {
      "label": "apply,-then-skip-the-check",
      "summary": "Apply, then skip the check: write the applicable sections as `--apply` does today, skip the spec check, print `ID QUESTION: ...`."
    },
    {
      "label": "apply-and-spec-check",
      "summary": "Apply and spec-check: write the sections, run the spec check, and print the question as well."
    }
  ],
  "recommendation": {
    "label": "hold-the-slice",
    "reasoning": "a draft with open questions has neutral text for the open choices, and the owner's answer gives the redraft."
  },
  "decision": "hold-the-slice",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Take recommendations (Recommended)' for S808's design questions; chose the recommendation.",
  "refs": [
    "S808"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---

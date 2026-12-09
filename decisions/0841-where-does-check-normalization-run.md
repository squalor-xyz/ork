---
{
  "id": 841,
  "title": "Where does Check normalization run?",
  "status": "decided",
  "key": "spec.draft-check-normalize",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "in-the-draft",
      "summary": "In the draft: `RunSpecDraft` normalizes the Check text, so the shown text, the `slicer edit` command and the written text are the same in the TUI, the interactive command and `--apply`"
    },
    {
      "label": "in-`--apply`-only",
      "summary": "In `--apply` only: the apply call carries a flag, the daemon normalizes the text it writes, and the TUI and the interactive command keep the role's text"
    }
  ],
  "recommendation": {
    "label": "in-the-draft",
    "reasoning": "one place, and what the owner approves is what is written."
  },
  "decision": "in-the-draft",
  "rationale": "Same answer as adj 833 (Jon, session 8d711f67, 2026-12-01, 'Take recommendations'): normalize in the draft.",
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

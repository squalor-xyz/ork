---
{
  "id": 833,
  "title": "Where does the Check normalizer run?",
  "status": "decided",
  "key": "draft.check-normalize-where",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "engine-draft",
      "summary": "Engine draft: `RunSpecDraft` normalizes the Check section before it computes problems, so the CLI, the TUI and `spec.draft-apply` all show and write the same text."
    },
    {
      "label": "cli---apply-only",
      "summary": "CLI --apply only: the CLI rewrites the text before it applies. The TUI and the plain prompt keep the role's raw Check."
    },
    {
      "label": "daemon-apply",
      "summary": "Daemon apply: `spec.draft-apply` rewrites the text as it writes it. The shown text and the written text differ."
    }
  ],
  "recommendation": {
    "label": "engine-draft",
    "reasoning": "the owner approves exactly the text that gets written, and Check problems are computed on that text."
  },
  "decision": "engine-draft",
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

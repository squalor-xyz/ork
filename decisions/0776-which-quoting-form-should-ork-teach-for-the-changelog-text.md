---
{
  "id": 776,
  "title": "Which quoting form should ork teach for the changelog text?",
  "status": "decided",
  "key": "roles.changelog-add-quoting",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S751: implementers were denied slicer changelog add with backticks inside double quotes.",
  "options": [
    {
      "label": "single-quotes",
      "summary": "--text '...' with no apostrophe in the text"
    },
    {
      "label": "stdin",
      "summary": "--stdin with a heredoc or pipe"
    },
    {
      "label": "allowlist",
      "summary": "an allowlist rule only"
    }
  ],
  "recommendation": {
    "label": "single-quotes",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "single-quotes",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S751"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

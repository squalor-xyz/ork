---
{
  "id": 728,
  "title": "Do the release-target views get their own fixtures or go into the existing ones?",
  "status": "decided",
  "key": "ui.release-target-fixtures",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S673: add CLI render fixtures whose items carry a release target and planned wave.",
  "options": [
    {
      "label": "two-new",
      "summary": "status-release-target and summary-release-target, not default"
    },
    {
      "label": "extend",
      "summary": "put release targets into status-engine and summary-real"
    },
    {
      "label": "combined",
      "summary": "one release-target fixture with both views"
    }
  ],
  "recommendation": {
    "label": "two-new",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "two-new",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S673"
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

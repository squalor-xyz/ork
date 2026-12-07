---
{
  "id": 1027,
  "title": "How should a brief square the no-joined-pattern rule with the quoted joined -run lines it lists as runnable?",
  "status": "decided",
  "key": "brief.run-pipe-rule",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "scope-rule",
      "summary": "the rule says only an unquoted pipe is denied and a listed quoted line runs as listed"
    },
    {
      "label": "flag-lines",
      "summary": "the rule stays and ork marks each listed joined line, telling the role to run one command per test"
    }
  ],
  "recommendation": {
    "label": "scope-rule",
    "reasoning": "ork's matchers allow the quoted form, and adj 659 chose quoting so roles can run these lines"
  },
  "decision": "scope-rule",
  "rationale": "Standing delegation (routine spec-ahead question, take the recommendation), session 75648398, 2026-12-06.",
  "refs": [
    "S1071"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---

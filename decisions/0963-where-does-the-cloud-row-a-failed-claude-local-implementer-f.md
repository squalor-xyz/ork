---
{
  "id": 963,
  "title": "Where does the cloud row a failed claude-local implementer falls back to come from?",
  "status": "decided",
  "key": "roles.local-cloud-fallback",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "options": [
    {
      "label": "caller",
      "summary": "The launch passes a cloud row after the local one (repeated --implementer); ork warns in the plan when a chain is local-only"
    },
    {
      "label": "append",
      "summary": "ork appends the matrix's cloud rows after a local row (narrows adj 134)"
    }
  ],
  "recommendation": {
    "label": "caller",
    "reasoning": "Keeps adj 134's full-chain override."
  },
  "decision": "caller",
  "rationale": "Jon chose this in the question prompt, session 1783f04d, 2026-12-05: 'Caller passes it'.",
  "refs": [
    "S1238"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

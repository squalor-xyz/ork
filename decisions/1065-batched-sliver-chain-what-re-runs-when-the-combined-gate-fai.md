---
{
  "id": 1065,
  "title": "Batched sliver chain: what re-runs when the combined gate FAILs?",
  "status": "decided",
  "key": "roles.sliver-batch-fail",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "S1590 batched sliver review (adj 1064).",
  "options": [
    {
      "label": "fix-round",
      "summary": "One implementer fix round on the whole branch, then re-review and re-gate"
    },
    {
      "label": "blamed-sliver",
      "summary": "Re-run only the sliver the gate blames"
    }
  ],
  "recommendation": {
    "label": "fix-round"
  },
  "decision": "fix-round",
  "rationale": "Jon chose: Fix round on combined diff",
  "refs": [
    "S1590"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

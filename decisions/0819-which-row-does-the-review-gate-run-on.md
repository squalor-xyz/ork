---
{
  "id": 819,
  "title": "Which row does the review gate run on?",
  "status": "decided",
  "key": "relay.gate-row-model",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Question: Which row does the review gate run on?\nOptions:\n1. Sonnet medium: Claude Code sonnet at medium, a new Gate row ahead of r6 (a cheaper model, a fresh session, no resume of the reviewer's)\n2. Opus low: Claude Code opus at low, a new Gate row ahead of r6 (same model as the reviewer, so the gate can still resume the reviewer's session)\n3. Haiku: Claude Code haiku at the project's highest effort, the cheapest model (the Haiku rows are slivers-only today, rule u8)\nRecommend: 2 - same model as the reviewer, so the gate keeps resuming the reviewer's session and the saving comes from effort only. Option 1 saves more per token but its fresh session reads the full diff again, and the saving is not measured.\nDecision key: relay.gate-row-model",
  "decision": "Opus low: Claude Code opus at low, a new Gate row ahead of r6 (same model as the reviewer, so the gate can still resume the reviewer's session)",
  "rationale": "Answered in ork on 2026-12-01: Which row does the review gate run on? (S810)",
  "narrowed_by": [
    {
      "id": 1484,
      "scope": "the gate runs gpt-6.2-sol medium, or sonnet low on size S during the Codex review trial; opus low is the backup"
    }
  ],
  "refs": [
    "S810"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1484: the gate runs gpt-6.2-sol medium, or sonnet low on size S during the Codex review trial; opus low is the backup"
    }
  ]
}
---

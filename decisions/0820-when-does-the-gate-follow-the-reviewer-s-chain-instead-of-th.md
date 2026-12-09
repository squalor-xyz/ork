---
{
  "id": 820,
  "title": "When does the gate follow the reviewer's chain instead of the matrix Gate rows?",
  "status": "decided",
  "key": "relay.gate-chain-source",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Question: When does the gate follow the reviewer's chain instead of the matrix Gate rows?\nOptions:\n1. Fall back and follow overrides: the gate uses the reviewer's chain when no Gate row has an adapter, and a launch override of the reviewer's chain replaces the gate's chain too (S83 behaviour in those two cases)\n2. Matrix only: the gate always uses the Gate rows, a plan with no usable Gate row is refused, and a reviewer override at launch leaves the gate on its rows\n3. Fall back, ignore overrides: the gate uses the reviewer's chain only when no Gate row has an adapter, and a reviewer override at launch leaves the gate on its rows\nRecommend: 1 - it keeps today's plans for projects with no Gate row and for owners who override the reviewer at launch, and the existing tests stay valid.\nDecision key: relay.gate-chain-source",
  "decision": "Fall back and follow overrides: the gate uses the reviewer's chain when no Gate row has an adapter, and a launch override of the reviewer's chain replaces the gate's chain too (S83 behaviour in those two cases)",
  "rationale": "Answered in ork on 2026-12-01: When does the gate follow the reviewer's chain instead of the matrix Gate rows? (S810)",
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
    }
  ]
}
---

---
{
  "id": 1058,
  "title": "When gate FAILs escalate the implementer row (S1530), when does a run stop?",
  "status": "decided",
  "key": "engine.gate-fail-escalation-limit",
  "tags": [
    "engine"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-07",
  "decided_at": "2026-12-08",
  "context": "adj 1040 (rule u8): a sliver, split part or whole slice that fails its gate twice moves up its ladder. Checked on main 2026-12-07: a gate FAIL does not advance the chain today. currentEntry (internal/engine/engine.go) moves to the next lineup row only for a fallbackExit exit (rate_limited, out_of_credits, error; internal/engine/ledger.go), and a FAIL is a gate round that exits ok with verdict FAIL. The gate step in internal/engine/states.go counts it in rec.Fails and stops the run at rec.Fails >= 3 ('the slice failed its gate N times'); a resume resets Fails to 0 (adj 482). With escalation after two FAILs on one row, the third FAIL stops the run, so the escalated row gets one round.",
  "options": [
    {
      "label": "per-row",
      "summary": "Each row gets two FAILs; after the second FAIL on the last row of the chain the run stops. The total stop at 3 goes.",
      "tradeoffs": "Matches u8 literally; a four-row piece ladder can run 8 gate rounds and their cost before it stops."
    },
    {
      "label": "keep-3",
      "summary": "Keep the stop at the third FAIL in total; the escalated row gets one round.",
      "tradeoffs": "Cheapest; escalation is reached once and gets one try."
    },
    {
      "label": "total-6",
      "summary": "Escalate after two FAILs per row, and stop at the sixth FAIL in total.",
      "tradeoffs": "Bounded cost, about three rows' worth; a long ladder may stop before its top row."
    }
  ],
  "recommendation": {
    "label": "per-row",
    "reasoning": "u8 says a piece moves up after two FAILs, which only means something if the next row also gets two; the chain end is a natural, already handled stop (fallbackReasons)."
  },
  "decision": "per-row",
  "rationale": "Jon, interactive question in session 2026-12-08, chose the recommendation: per row, two FAILs each.",
  "refs": [
    "S1530"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

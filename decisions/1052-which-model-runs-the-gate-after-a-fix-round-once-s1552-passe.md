---
{
  "id": 1052,
  "title": "Which model runs the gate after a fix round, once S1552 passes clean first rounds in code?",
  "status": "decided",
  "key": "relay.gate-fix-round-row",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-07",
  "decided_at": "2026-12-08",
  "context": "S1552 (owner approval 2026-12-07) passes a clean round-1 gate in code with no model call. Gates after a fix round stay a model call. Today both run the matrix Gate rows: r38 Claude opus low, r50 Codex gpt-6.1-sol medium fallback. The owner said the fix-round row may drop to sonnet low or haiku and asked for the choice to be recorded in adj. Since Dec 1, 83 of 90 gate verdicts were PASS and 34 gates followed a clean first round (S1552 Goal). How the 7 FAILs split between first-round and fix-round gates was not counted. The matrix When fields (size, effort, importance, urgency, well-specified, split, sliver) have no round condition, so options other than keep need a follow-up slice that adds a fix-round Gate row and makes ork pick it. S1552 itself changes no gate model and works with any answer.",
  "options": [
    {
      "label": "keep",
      "summary": "Fix-round gates keep the matrix Gate rows (r38 opus low, then r50)",
      "tradeoffs": "No follow-up work; the gate that finds the FAILs stays on the strongest row; saving comes only from S1552's in-code passes"
    },
    {
      "label": "sonnet-low",
      "summary": "Fix-round gates run Claude sonnet low, with r38 and r50 as fallback",
      "tradeoffs": "Cheaper per gate; still reads the diff against earlier findings and the check evidence; needs a follow-up slice for a fix-round Gate row"
    },
    {
      "label": "haiku",
      "summary": "Fix-round gates run Claude haiku (high), with r38 and r50 as fallback",
      "tradeoffs": "Cheapest; most risk of passing an incomplete fix in the gates that remain a model call; needs the same follow-up slice"
    }
  ],
  "recommendation": {
    "label": "sonnet-low",
    "reasoning": "After S1552 the remaining model gates are fix-round gates, a narrow check of a known diff against named findings; sonnet low should hold that, while haiku is riskier exactly where the FAILs occur. Revisit with gate FAIL counts after S1552 lands."
  },
  "decision": "sonnet-low",
  "rationale": "Jon, interactive question in session 2026-12-08, chose the recommendation: sonnet low.",
  "refs": [
    "S1552"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "amend",
      "note": "context, tradeoffs haiku",
      "was": {
        "context": "S1552 (owner approval 2026-12-07) passes a clean round-1 gate in code with no model call. Gates after a fix round stay a model call. Today both run the matrix Gate rows: r38 Claude opus low, r50 Codex gpt-6.1-sol medium fallback. The owner said the fix-round row may drop to sonnet low or haiku and asked for the choice to be recorded in adj. Since Dec 1, 83 of 90 gate verdicts were PASS and 34 gates followed a clean first round; the 7 FAILs are all in the gates that S1552 leaves on a model. The matrix When fields (size, effort, importance, urgency, well-specified, split, sliver) have no round condition, so options other than keep need a follow-up slice that adds a fix-round Gate row and makes ork pick it. S1552 itself changes no gate model and works with any answer.",
        "options": [
          {
            "label": "haiku",
            "tradeoffs": "Cheapest; most risk of passing an incomplete fix, and these are the gates where every FAIL since Dec 1 happened; needs the same follow-up slice"
          }
        ]
      }
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

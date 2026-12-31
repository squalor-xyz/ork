---
{
  "id": 1504,
  "title": "S1512 already fixes this bug; what should happen to S1523?",
  "status": "decided",
  "key": "autopilot.s1523-q1",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-31",
  "context": "Question: S1512 already fixes this bug; what should happen to S1523?\nOptions:\n1. close: retire S1523 as already done by S1512, with no code, test or docs change\n2. tests only: keep the code and S1512's rule, and add only the \"mark after a symbol\" row, which passes today, as a regression guard (no failing test first)\n3. as written: cut the note at its first backtick, which lets a later (new) with no backtick before it mark the file again in this one reader\nRecommend: 1 - the reported false finding no longer happens, and option 3 would partly undo S1512",
  "options": [
    {
      "label": "close",
      "summary": "retire S1523 as already done by S1512, with no code, test or docs change"
    },
    {
      "label": "tests only",
      "summary": "keep the code and S1512's rule, and add only the \"mark after a symbol\" row, which passes today, as a regression guard (no failing test first)"
    },
    {
      "label": "as written",
      "summary": "cut the note at its first backtick, which lets a later (new) with no backtick before it mark the file again in this one reader"
    }
  ],
  "recommendation": {
    "label": "close",
    "reasoning": "the reported false finding no longer happens, and option 3 would partly undo S1512"
  },
  "decision": "close",
  "rationale": "Routine question; recommended option under Jon's standing delegation (session 2026-12-30): S1512 landed and fixed the reported false finding.",
  "refs": [
    "S1523"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---

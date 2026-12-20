---
{
  "id": 1327,
  "title": "Spec draft of S1248 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1248-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "The draft covers names that differ from a definition only in letter case, which is the S1223 case. Whether to also flag a call with no match at all is open. The text above has no test or behaviour for it.\n\nQuestion: Should the brief also flag a spec call that matches no definition at all?\nOptions:\n1. case-only: flag a name only when the worktree defines it with different letter case.\n2. all-missing: also list every bare call name with no definition, which includes functions the slice is about to add.\nRecommend: 1 - it catches the reported case, while option 2 would flag most new functions a spec names.\nDecision key: briefs.spec-symbol-flag",
  "decision": "case-only: flag a name only when the worktree defines it with different letter case.",
  "rationale": "Jon chose 'Case-only (Recommended)'.",
  "refs": [
    "S1248"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-18",
      "event": "amend",
      "note": "context",
      "was": {
        "context": "The draft covers names that differ from a definition only in letter case, which is the S1223 case. Whether to also flag a call with no match at all is open. The text above has no test or behaviour for it.\n\nQuestion: Should the brief also flag a spec call that matches no definition at all?\nOptions:\n1. case-only: flag a name only when the worktree defines it with different letter case.\n2. all-missing: also list every bare call name with no definition, which includes functions the slice is about to add.\nRecommend: 1 - it catches the reported case, while option 2 would flag most new functions a spec names.\nDecision key: briefs.spec-symbol-flag\n\nS1262 QUESTION:"
      }
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1358,
  "title": "Spec draft of S1329 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1329-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How should S1329 fix the denied env-prefixed Check command?\nOptions:\n1. Denial hint: keep adj 1029 as is. When the hook denies a cited-path command that is not a verbatim admitted Check line, the reason says to run the Check line word for word. This is what the draft above specifies.\n2. ork api wrapper: add an `ork api` subcommand that runs one admitted Check line of the slice by its number. The role then needs no env prefix and no hook exception.\n3. Close as already covered: adj 1029 and `admittedCheckLines` admit this form. Close the slice with no code, since the report does not show whether the line was admitted or the implementer changed it.\nRecommend: 1 - it is the smallest change and it exposes the cause the report left unclear. The wrapper adds a new component for a case the hook already handles.\nDecision key: launch.check-line-env-denial",
  "decision": "1 denial hint",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule: smallest change, keeps adj 1029.",
  "refs": [
    "S1329"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

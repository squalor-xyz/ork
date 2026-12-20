---
{
  "id": 1353,
  "title": "Spec draft of S1308 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1308-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How should S1308 give a reviewer a ready command for the codeName regex guard?\nOptions:\n1. Multi-range deletion: a Mutation line (and Check anchor) may list several line ranges, so one overlay removes the guard's `if` line and closing brace together.\n2. Equivalent status: a Mutation line may end `| equivalent` instead of `| red`, and the overlay lists it as an implementer-claimed equivalent mutant with no command.\n3. Both: multi-range deletion plus the equivalent status.\n4. Drop the slice: ork cannot decide mechanically that a mutant is equivalent, so the by-hand report stays.\nRecommend: 1 - it gives the reviewer a command to run, and it needs no claim that ork cannot verify. The sections above are drafted to this option.\nDecision key: overlay.guard-mutation",
  "decision": "1 multi-range deletion",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1308"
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

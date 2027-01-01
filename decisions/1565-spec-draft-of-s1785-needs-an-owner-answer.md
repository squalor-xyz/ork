---
{
  "id": 1565,
  "title": "Spec draft of S1785 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1785-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1786 already lets a flagged tracking-only slice pass; what is left for S1785?\nRoutine: yes\nThe tracking-only flag is set by hand. I found no ork prompt that sets it or mentions it. The empty-round message does not name it either, and of the docs only `docs/design.md` describes it.\nOptions:\n1. Close as covered: retire S1785 with no change, since S1786 handles the reported case through the flag.\n2. Name the flag: keep the explicit flag and have the empty-round message in `internal/engine/states.go` tell the owner about it, with a matching test and doc update.\n3. Read the Check text: also pass an unflagged slice whose Check says it changes no source file, which widens the 2026-12-11 choice of an explicit flag.\nRecommend: 1 - the reported failure is already fixed, and matching free text in Check could pass a round that did no work.\nDecision key: engine.tracking-only-declare",
  "decision": "engine.tracking-only-declare: 1 - Close as covered",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1785 needs an owner answer",
  "refs": [
    "S1785"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

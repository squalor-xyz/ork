---
{
  "id": 1597,
  "title": "Spec draft of S1865 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1865-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "S1858 is done and covers this slice's title. I ran the three focused tests above on the main checkout and all passed. I did not run the full suite, go vet, gofmt, slicer check or adj lint.\n\nQuestion: S1865 duplicates the finished S1858; what should happen to it?\nRoutine: yes\nOptions:\n1. Retire: retire S1865 as a duplicate of S1858 and build nothing\n2. Extend to parts: keep S1865 and also give the section to part rounds, since the condition at internal/engine/round.go:1260 admits only the implementer role; this needs a new spec\nRecommend: 1 - the reported problem is fixed and tested, and nothing read here shows a part round hitting it",
  "decision": "#1: 1 - Retire",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1865 needs an owner answer",
  "refs": [
    "S1865"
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

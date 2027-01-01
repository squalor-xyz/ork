---
{
  "id": 1599,
  "title": "Spec draft of S1866 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1866-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: S1808 already covers most of S1866, so what should S1866 still do?\nS1808 (done) lets an implementer ask ork to run a Check row outside the sandbox, and the round check already runs every runnable Check row there. adj 1156 records S1866 as a duplicate of S1808. The guide does not mention `Test run:`. The brief's sections follow option 1. If you choose option 2, retire the slice instead of building it. If you choose option 3, it needs a new draft.\nOptions:\n1. Document the recipe: add one guide paragraph on running a spike probe as a Check row, with its limits, and change no code.\n2. Retire as covered: retire S1866 as a duplicate of S1808 and change nothing.\n3. Same-round probe: design a new way for ork to run a named probe while the role is still running and return the output in that round.\nRecommend: 1 - it costs one paragraph and closes the only gap found, while option 3 adds a live channel that no evidence since S1808 asks for.\nDecision key: roles.spike-probe-run",
  "refs": [
    "S1866"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

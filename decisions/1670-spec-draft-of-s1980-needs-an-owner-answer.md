---
{
  "id": 1670,
  "title": "Spec draft of S1980 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1980-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: S1980 overlaps S1972 and S1974; what should it build?\nRoutine: yes\nNeither S1972 nor S1974 has changed the code yet. S1972 takes strings only from the removed-phrases line (adj 1664), which covers kept text. S1974 reads only string literals, which covers comments.\nThe two also disagree: S1974 as specced (adj 1666) matches backticked Implement spans that hold a space, which would bring kept text such as `env TMPDIR=` back. Check this before both are built.\nOptions:\n1. Comment skip only: build the small comment filter now and leave kept text to S1972's rule.\n2. Retire S1980: let S1974 cover comments and S1972 cover kept text, with no separate work.\n3. Comments and a Kept phrases line: also add a declared line whose phrases the list never matches, which covers kept text under either source rule.\nRecommend: 1 - it fixes the comment noise without waiting on either sibling, though S1974 would later replace it.\nDecision key: brief.template-tests-kept-text",
  "decision": "brief.template-tests-kept-text: 1 - Comment skip only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1980 needs an owner answer",
  "refs": [
    "S1980"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---

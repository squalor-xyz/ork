---
{
  "id": 1650,
  "title": "Spec draft of S1953 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1953-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1919 already prints the codemap note once per temp directory. What happens to S1953?\nRoutine: yes\nS1919 is done and its Why names S1953 as reporting the same repeat. I ran TestAPICodemapNoteOncePerTempDir and TestAPICodemapNoteRepeatsWithoutAUsableTempDir with -v in the main checkout, and both passed.\nOptions:\n1. Retire as duplicate: close S1953 against S1919, with no code change.\n2. Extend to once per session: keep S1953 open and define a session wider than one role round, which needs a marker shared across rounds and a new spec.\nRecommend: 1 - the title accepts once per call or once per session, and each role round now sees the note once.",
  "decision": "#1: 1 - Retire as duplicate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1953 needs an owner answer",
  "refs": [
    "S1953"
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

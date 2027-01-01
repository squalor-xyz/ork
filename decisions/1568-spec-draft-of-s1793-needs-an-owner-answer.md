---
{
  "id": 1568,
  "title": "Spec draft of S1793 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1793-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork flag a stale `ork:passes-on-base` marker?\nRoutine: yes\nThe reported test could have no `Test` line at all, because adj 1294 narrows those lines to added, named and changed tests.\nOptions:\n1. Advisory list: a separate list in the reviewer's Base overlays section, with the guard note dropped from the test's line\n2. Test line only: replace the guard note on the listed `Test` line, which misses tests left out by narrowing or the cap\n3. Gate the implementer: hand the slice back until the marker is removed, which blocks on a detection that does not typecheck\nRecommend: 1 - it catches left-out tests and follows the advisory pattern of the section without blocking a run\nDecision key: overlay.stale-guard-marker",
  "decision": "overlay.stale-guard-marker: 1 - Advisory list",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1793 needs an owner answer",
  "refs": [
    "S1793"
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

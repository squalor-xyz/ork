---
{
  "id": 1585,
  "title": "Spec draft of S1846 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1846-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should the brief tell a made-up test-input path from a real missing reference?\nRoutine: yes\nOptions:\n1. Test text and missing top directory: skip only in Failing tests, or in an Implement step naming a Go test or test file, when the first directory is not in the checkout.\n2. Test text only: skip every missing path in that text, which also hides missing files under real directories.\n3. Placeholder names: skip any path whose first directory is a single letter, which misses names like `foo/bar.json` and changes existing test rows.\nRecommend: 1 - it drops the reported case and hides the least, though a bare sibling-repo path inside test text is no longer listed.\nDecision key: brief.bare-ref-test-inputs",
  "decision": "brief.bare-ref-test-inputs: 1 - Test text and missing top directory",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1846 needs an owner answer",
  "refs": [
    "S1846"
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

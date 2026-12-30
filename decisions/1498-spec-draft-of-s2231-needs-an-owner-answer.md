---
{
  "id": 1498,
  "title": "Spec draft of S2231 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2231-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: How should the launch check tell an example path such as ../x from a real missing citation?\nRoutine: yes\nUnder option 1, a citation whose sibling repository name is misspelled, or a whole sibling repository that is not checked out, no longer refuses the launch.\nOptions:\n1. absent-sibling: skip a missing ../ path when the first name it gives outside the project does not exist; a missing file in an existing sibling still refuses the launch\n2. failing-tests: skip a missing ../ path named in the Failing tests section; an example in Implement or Check still refuses the launch\n3. example-marker: skip a missing path only on a line marked (example); nothing is skipped by guess, but S1511 and each later slice must be edited to add the mark\nRecommend: 1 - it fixes S1511 with no slice edit, works in every section and follows the S1904 rule for rooted words\nDecision key: roles.cited-paths-examples",
  "decision": "roles.cited-paths-examples: 1 - absent-sibling",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2231 needs an owner answer",
  "refs": [
    "S2231"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

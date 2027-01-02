---
{
  "id": 1666,
  "title": "Spec draft of S1974 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1974-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which Implement text counts as a line the slice changes or removes?\nRoutine: yes\nOptions:\n1. Phrase or removed phrase: a backticked span with white space, or any phrase on the Removed phrases line, that occurs in the template.\n2. Rare span: a backticked span that occurs on exactly one line of the template, single word or not.\n3. Removed phrases only: ignore backticked spans and use only the Removed phrases line.\nRecommend: 1 - it drops single words like project and --json, and keeps quoted lines and declared removals.\nDecision key: brief.template-test-text\n\nQuestion: What counts as a test reading the changed template?\nRoutine: yes\nOptions:\n1. Package reach: the test is in the template's package, imports that package, or names the template's file in a string.\n2. File name only: the test names the template's file in a string.\n3. No reading rule: any test with the qualifying text in a string literal is listed.\nRecommend: 1 - it keeps tests that assert on rendered output, which option 2 misses; tests that reach the template only through another package are still missed.\nDecision key: brief.template-test-reach",
  "decision": "brief.template-test-text: 1 - Phrase or removed phrase\nbrief.template-test-reach: 1 - Package reach",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1974 needs an owner answer",
  "refs": [
    "S1974"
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

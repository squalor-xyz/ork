---
{
  "id": 1617,
  "title": "Spec draft of S1905 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1905-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: When is a new test a candidate duplicate?\nRoutine: yes\nOptions:\n1. One covering test: every red mutation of the test also reddens the same other new test.\n2. Any mix of tests: each red mutation of the test reddens some other new test, not always the same one.\nRecommend: 1 - it names one test to merge into, as adj 1116 review findings do, and flags fewer tests that are not real repeats.\nDecision key: review.duplicate-test-cover\n\nQuestion: How does the mutation table show every new test a mutation reddens?\nRoutine: yes\nOptions:\n1. Ask in the prompts: the implementer runs all new tests under each mutation and writes one line for each red test.\n2. ork runs them: ork runs each line-deletion mutation against all new tests itself, at the cost of extra test runs and with no cover for other mutations.\n3. Table as it is: compare only what is written today, so the check will rarely find anything.\nRecommend: 1 - it is a small prompt change that covers every kind of mutation and adds no ork test runs.\nDecision key: report.mutation-all-tests",
  "decision": "review.duplicate-test-cover: 1 - One covering test\nreport.mutation-all-tests: 1 - Ask in the prompts",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1905 needs an owner answer",
  "refs": [
    "S1905"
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

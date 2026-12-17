---
{
  "id": 1283,
  "title": "Spec draft of S1160 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1160-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The sections above hold only the part that does not depend on this answer: the reviewer reports the two counts, or \"unknown\". The reviewer is read-only and reads outside the worktree only where the brief names a reference. ork cannot tell from a command which files a test reads. Options 1 to 3 would add to Files, Failing tests and Implement.\n\nQuestion: Where should the two file counts for an external-checkout Check come from?\nOptions:\n1. test-prints: the spec draft and spec check prompts require such a Check to print \"touches N of M files\", and the reviewer reports that line.\n2. reviewer-counts: the brief names the external checkout as a read-only reference, and the reviewer counts the files and reads the test's globs.\n3. ork-counts: the Check declares the checkout root and file pattern, and ork counts the files and puts the numbers in the reviewer's brief.\n4. report-only: change only the reviewer prompt, which reports whatever counts it can already see, or \"unknown\".\nRecommend: 1 - the test knows what it reads, code does the counting, and ork needs no new data model or read access.\nDecision key: review.checkout-coverage",
  "decision": "review.checkout-coverage = 1, test-prints: the spec draft and spec check prompts require an external-checkout Check to print \"touches N of M files\", and the reviewer reports that line.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1160"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

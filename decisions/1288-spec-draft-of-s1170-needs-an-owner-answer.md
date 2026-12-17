---
{
  "id": 1288,
  "title": "Spec draft of S1170 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1170-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: Which tests make a new testdata file draw the warning?\nThe evidence is a test that lists testdata and compares it with a generator's output. Some tests list a fixture directory only to loop over it, and accept extra files.\nOptions:\n1. listing-and-generator: warn when a test function lists the directory and its test file also runs a process with exec.Command\n2. any-listing: warn when any test function lists the directory with os.ReadDir, with or without a generator\nRecommend: 1 - it matches the reported case and stays quiet for tests that only loop over fixtures, but misses exact-set tests written wholly in Go\nDecision key: brief.testdata-lock-rule",
  "decision": "brief.testdata-lock-rule = 1, listing-and-generator: warn when a test function lists the directory and its test file also runs a process with exec.Command.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1170"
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

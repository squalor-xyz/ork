---
{
  "id": 1205,
  "title": "How does ork recognize a slice that changes a test output setting?",
  "status": "decided",
  "key": "review.check-log-compare-trigger",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How does ork recognize a slice that changes a test output setting?\nOptions:\n1. Path patterns: a fixed list of file names and globs, such as logger or test-runner config (for example `*.runsettings`, `xunit.runner.json`, `logging.json`), kept in ork's code.\n2. Diff text match: scan the branch diff for added lines with words like quiet, verbosity, loglevel or logger.\n3. Reviewer decides: always add the comparison (changed lines against the base round) and leave the reviewer to judge relevance.\nRecommend: 3 - ork cannot know every project's settings files, and an always-on advisory section needs no maintained list.\nDecision key: review.check-log-compare-trigger",
  "decision": "Reviewer decides: always add the comparison (changed lines against the base round) and leave the reviewer to judge relevance.",
  "rationale": "Answered in ork on 2026-12-15: How does ork recognize a slice that changes a test output setting? (S1809)",
  "refs": [
    "S1809"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---

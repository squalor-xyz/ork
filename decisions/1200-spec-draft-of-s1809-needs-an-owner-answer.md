---
{
  "id": 1200,
  "title": "Spec draft of S1809 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1809-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: How does ork recognize a slice that changes a test output setting?\nOptions:\n1. Path patterns: a fixed list of file names and globs, such as logger or test-runner config (for example `*.runsettings`, `xunit.runner.json`, `logging.json`), kept in ork's code.\n2. Diff text match: scan the branch diff for added lines with words like quiet, verbosity, loglevel or logger.\n3. Reviewer decides: always add the comparison (changed lines against the base round) and leave the reviewer to judge relevance.\nRecommend: 3 - ork cannot know every project's settings files, and an always-on advisory section needs no maintained list.\nDecision key: review.check-log-compare-trigger\n\nQuestion: What does the comparison flag?\nOptions:\n1. Identical log: the round log hashes the same as the base round's log (reuses `LogSHA256`).\n2. Same noise lines: lines matching a pattern (such as \"Skipped\") appear in both logs with similar counts.\n3. Line-set diff: list the lines that appear in both logs after removing timestamps and durations.\nRecommend: 3 - a whole-log hash differs on timing alone, and a fixed pattern fits only one project.\nDecision key: review.check-log-compare-method",
  "rationale": "Superseded: the draft's question was settled by adj 1205 and 1206, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1809"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---

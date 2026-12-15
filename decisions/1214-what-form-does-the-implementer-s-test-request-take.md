---
{
  "id": 1214,
  "title": "What form does the implementer's test request take?",
  "status": "decided",
  "key": "roles.implementer-test-run-form",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: What form does the implementer's test request take?\nContext: adj 1212 says \"a command or a file\" and leaves the form open. adj 1213 settles which commands are admitted.\nOptions:\n1. Report line: a line in the implementer's final report, for example `Test run: COMMAND`. ork reads it with the same kind of parser as `Mutation:` and `Timed event:` lines. The request is read when the round ends and the result returns in the next round's brief.\n2. Request file: the implementer writes a file of command lines in its worktree during the round. ork reads it at the end of the round. This needs a new file name and a rule for stale files.\n3. Both: ork reads the report line and the file, and merges them. This has two paths to keep and test.\nRecommend: 1 - it matches the report lines ork already parses, needs no new file in the worktree, and keeps the request in the report record.\nDecision key: roles.implementer-test-run-form",
  "decision": "Report line: a line in the implementer's final report, for example `Test run: COMMAND`. ork reads it with the same kind of parser as `Mutation:` and `Timed event:` lines. The request is read when the round ends and the result returns in the next round's brief.",
  "rationale": "Answered in ork on 2026-12-15: What form does the implementer's test request take? (S1808)",
  "refs": [
    "S1808"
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

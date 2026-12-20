---
{
  "id": 1328,
  "title": "Spec draft of S1262 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1262-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "Question: Which form of ls may name the run's refs dir?\nThe slice note of 2026-12-11 ties this slice to S1781, because you chose exact-argument entries over globs. The read-only allowlist already holds `Bash(ls*)`, so only the hook's path scan blocks the listing.\nOption 1 also needs `internal/daemon/runner.go` and `internal/daemon/runner_test.go` in Files, plus a test that the runner adds the entries. S1346 reports the same denial of `ls` on this directory.\nOptions:\n1. exact-entries: the runner adds exact `ls` entries (S1781) for the refs dir and each directory directly under it, and the hook lets an exact entry name them; flags and deeper paths stay denied.\n2. hook-ls: the hook lets any one plain `ls`, with any flags and no operators or `..`, name paths under the refs dir; no new allowlist entry.\n3. glob-only: change no code and retire the slice, because Glob already lists the directory and the brief names its files.\nRecommend: 1 - it follows your recorded choice of exact-argument entries and widens the least while still allowing the reported command.\nDecision key: launch.refs-dir-ls",
  "decision": "exact-entries: exact ls entries (S1781) for the refs dir and each directory directly under it; flags and deeper paths stay denied.",
  "rationale": "Jon chose 'Exact entries (Recommended)'.",
  "refs": [
    "S1262",
    "S1346"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-18",
      "event": "amend",
      "note": "context",
      "was": {
        "context": "Option 1 also needs `internal/daemon/runner.go` and `internal/daemon/runner_test.go` in Files, plus a test that the runner adds the entries. S1346 reports the same denial of `ls` on this directory.\nOptions:\n1. exact-entries: the runner adds exact `ls` entries (S1781) for the refs dir and each directory directly under it, and the hook lets an exact entry name them; flags and deeper paths stay denied.\n2. hook-ls: the hook lets any one plain `ls`, with any flags and no operators or `..`, name paths under the refs dir; no new allowlist entry.\n3. glob-only: change no code and retire the slice, because Glob already lists the directory and the brief names its files.\nRecommend: 1 - it follows your recorded choice of exact-argument entries and widens the least while still allowing the reported command.\nDecision key: launch.refs-dir-ls\n\nS1263 QUESTION:\nQuestion: Which go run form may a read-only role use on its temp-dir probe?\nContext: The slice note of 2026-12-11 points to exact-argument entries (S1781). The later Python grant (adj 1268) used a glob. Either form runs arbitrary code.\nOptions:"
      }
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

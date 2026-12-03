---
{
  "id": 884,
  "title": "Should the reviewer brief flag a Files line anchor whose range overlaps no diff hunk of that file?",
  "status": "decided",
  "key": "review.files-anchor-overlap",
  "asked_by": "ork orchestrator",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Reviewer tool feedback on S783 (run ork-20261202-180041-b661b44e), filed as S877. Triage by the orchestrator's subagent 2026-12-02.",
  "options": [
    {
      "label": "advisory",
      "summary": "a reviewer brief section lists each Files anchor of a changed file whose base-side range overlaps no hunk of git diff -U0 MERGEBASE -- FILE",
      "tradeoffs": "catches a stale or wrong anchor such as S783 docs/design.md:3542-3548 vs hunk 3554-3569; but specs also anchor context they only read (S716 cites land_test.go:122-199 newLandEnv), so it would list many true context anchors as noise"
    },
    {
      "label": "drop",
      "summary": "no new check; S867 (anchored quote check in spec check) and S885 (Files resolution names drifted symbols) cover stale anchors before the run",
      "tradeoffs": "no noise and no new code; a wrong anchor that is not stale is still only caught by the reviewer reading the diff"
    }
  ],
  "recommendation": {
    "label": "drop",
    "reasoning": "Files anchors mark context as well as edit sites, so a no-overlap rule would be noisy; the stale-anchor cases are handled before the run by S867 and S885."
  },
  "decision": "drop",
  "rationale": "Standing delegation 2026-11-29: take the recommendation on routine owner questions; recorded by Claude in the wave session 2026-12-02.",
  "refs": [
    "S877",
    "S867",
    "S885"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---

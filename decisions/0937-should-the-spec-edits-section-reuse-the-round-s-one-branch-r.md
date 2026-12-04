---
{
  "id": 937,
  "title": "Should the spec-edits section reuse the round's one branch read, or make its own merge-base read?",
  "status": "decided",
  "key": "brief.spec-edits-branch-read",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "Question: Should the spec-edits section reuse the round's one branch read, or make its own merge-base read?\nOptions:\n1. share: reviewer and gate pass their round's `branchChangeResult.MergeBase` into `specEditsBriefSection` (round.go is edited, no longer read only); architect and UI call `e.mergeBase` once each\n2. own read: keep Implement step 4 as written (`e.mergeBase` inside `specEditsBriefSection`); update `TestAProblemWithNoItemOrAStaleRenderStaysRed` (`internal/engine/engine_test.go`) and `TestBaseOverlayAndUntestedCallSitesShareOneBranchRead` (`internal/engine/baseoverlay_test.go`) to one more symbolic-ref and merge-base read per reviewer and gate round, and change the \"share one branch read\" text in docs/design.md\nRecommend: 1 - docs/design.md and two tests already promise that reviewer and gate rounds share one branch read; option 2 breaks that promise and turns both tests red\nDecision key: brief.spec-edits-branch-read\nEvidence: `TestAProblemWithNoItemOrAStaleRenderStaysRed` in engine_test.go asserts that `git -C P symbolic-ref` reads equal the number of implementer+reviewer+gate rounds. `TestBaseOverlayAndUntestedCallSitesShareOneBranchRead` in baseoverlay_test.go asserts the same for symbolic-ref and `merge-base main HEAD`. docs/design.md says \"The reviewer and the gate reuse their round's branch read\". Under step 4 as written, each reviewer and gate round reads both again (runRound calls `branchChange` for reviewer and gate, and step 4 adds `e.mergeBase`).\nFinding: anchor `internal/engine/brief.go:825-855` is now `internal/engine/brief.go:843-873` (`branchChange`).\nFinding: anchor `docs/design.md:2798-2803` is now `docs/design.md:2813-2818`. The brief's computed `2806-2811` points at the S1079 paragraph; the S814 item starts at line 2813.\nFinding: Implement step 5 should put the Prefix route `slicer show S04 --json --lean --root` after the exact main-checkout route (`--root P`), not just after the worktree route. clitest picks the first route that matches, and a P read also matches the prefix. If the prefix route comes first, today's code gets `baseRaw` from main, so `TestSpecEditsSectionComparesWithTheMergeBase` would pass before the change instead of failing.\nFinding: add `internal/engine/approval_test.go` to Files. `TestCardNamesHumanChecksItCouldNotRead`, `TestApprovalNotesWhenChecksCannotBeRead` and `TestApprovalRefusedWhenTheUnreadableChecksNoteFails` give the prefix route `slicer show S04` a Seq of 7 good replies, then \"ledger busy\". Today each reviewer and gate round uses one of those replies for its main-checkout read. After this slice that read is gone: these harnesses do not route `git -C W merge-base main HEAD`, so the section stops before any show call, and the busy reply no longer reaches the card read. Implement should say to drop one `good` reply for each read that is removed.\nFinding: Implement step 5 should say the archive route's `File` is an absolute path, for example a tar under `t.TempDir()`. clitest reads `File` with `os.ReadFile` from the fake's working directory.",
  "decision": "share: reviewer and gate pass their round's `branchChangeResult.MergeBase` into `specEditsBriefSection` (round.go is edited, no longer read only); architect and UI call `e.mergeBase` once each",
  "rationale": "Answered in ork on 2026-12-04: Should the spec-edits section reuse the round's one branch read, or make its own merge-base read? (S1020)",
  "refs": [
    "S1020"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 912,
  "title": "The vendor_out row's `owner` field has no source in the snapshot. How should this slice handle it?",
  "status": "decided",
  "key": "stats.report-vendor-owner",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Question: The vendor_out row's `owner` field has no source in the snapshot. How should this slice handle it?\nOptions:\n1. drop: remove `owner` from the `vendor_out` row and from TestLiveVendorOutRows. A zero `until` (shown as empty) already marks an owner mark with no end.\n2. wire field: add `Owner bool` (`json:\"owner,omitempty\"`) to `source.VendorOut` and set it from `engine.VendorOut.Owner` in the daemon's `vendorsOut`. This adds `internal/source/source.go` and `internal/daemon/vendors.go` to the slice's Files, plus a daemon test.\n3. derive: set `owner` true when `until` is zero. Owner marks that have an end would then read as not owner.\nRecommend: 1 - the page has no use for the field that the spec names, and option 2 widens a wire type beyond this slice's files\nDecision key: stats.report-vendor-owner\n\nFinding: `internal/source/source.go`, `VendorOut` (the type `Snapshot.VendorsOut` holds) has only `Vendor`, `Reason`, `Since` and `Until`. `internal/daemon/vendors.go`, `vendorsOut` drops `engine.VendorOut.Owner` when it copies. So TestLiveVendorOutRows and step 2d cannot fill `owner` as written. This is the question above.\nFinding: the existing `TestReportServerIgnoresOtherNotices` (`internal/cli/statsserve_test.go`) sends `{Project: \"p\", Parts: [\"items\"]}` and expects no rebuild. Step 5 makes an `items` notice rebuild, so this test fails, but the spec says existing `TestReportServer*` stay green. Add a step: change that notice's part to `goals` (or another part that is not `open` or `items`), and list the test under Files.\nFinding: the `roles` JSON field `min` is not defined. Write it as whole minutes since the role's `StartedAt`, matching `up_min`.\nFinding: `Snapshot.BehindMain` is a bool, while the summary row's `behind_main` is the int 0 today (`internal/relayreport/report.go`, `Build`). Say which type step 2e writes, for example 1 or 0 to keep the int.\nFinding: S915 has landed (status done). `renderPage` now decodes every row into `reportRunRow` through one typed `json.Unmarshal`. Step 3 should add the live kinds to that same loop. Any new row field whose name matches an existing `reportRunRow` field (Title, State, Slice, Vendor) must keep that field's type (string).\nFinding: anchor `internal/relayreport/report.go:49` (the summary row) is now `:52`. `report.go:220-250` (`renderPage`) is now `:247-314`.\nFinding: anchor `internal/relayreport/report.html:22-24` is now `:21-23` (header 21-22, grid start 23, Progress at 24). `report.html:42` (the closing note) is now `:59`.\nFinding: anchor `internal/relayreport/report_test.go:155-213` is now about `:205-270` (`TestReportHTMLIsSelfContained` at 205, `TestReportHTMLRefreshesItself` at 252). `reportClock` is at `report_test.go:25`, not `:24`.\nFinding: anchor `docs/guide.md:1411-1424` (the `--serve` paragraph) is now `:1427-1439`. Anchor `docs/design.md:4276-4300` (the S859 paragraph) is now `:4357-4382`, in both Files and Implement step 6.\nFinding: Implement step 6's design paragraph `*Proposed (S892, adj 882, adj 897):*` cites decided records (adj 882, adj 897). Drop the *Proposed* marker and keep the citations: `(S892, adj 882, adj 897):`.",
  "decision": "drop: remove `owner` from the `vendor_out` row and from TestLiveVendorOutRows. A zero `until` (shown as empty) already marks an owner mark with no end.",
  "rationale": "Answered in ork on 2026-12-03: The vendor_out row's `owner` field has no source in the snapshot. How should this slice handle it? (S892)",
  "refs": [
    "S892"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---

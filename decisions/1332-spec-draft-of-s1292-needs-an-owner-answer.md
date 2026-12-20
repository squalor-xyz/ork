---
{
  "id": 1332,
  "title": "Spec draft of S1292 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1292-draft",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "S1283 (done) has the same title and source (adj 969) as S1292. I ran TestDashboardScriptsParseWithNode in the main checkout: it passed as a skip, with \"node not on PATH (adj 976)\". The CI workflow runs `go test` on `ubuntu-latest` and has no node setup step. I believe that runner image ships node, but that is general knowledge and I did not check it in a CI log.\n\nQuestion: S1292 duplicates the finished S1283. What should happen to it?\nOptions:\n1. Close as duplicate: retire S1292 without a relay run, pointing to S1283 and adj 976.\n2. Run as verification: keep this no-change spec and only confirm that the S1283 check is still there.\n3. Reopen adj 976: also allow a node --check command for roles where node is on PATH, which needs a new decision and a rewritten spec.\nRecommend: 1 - the proposal is already delivered, so a relay run would change nothing.",
  "decision": "close: retire the slice as a duplicate of finished work.",
  "rationale": "Jon chose 'Close both (Recommended)'.",
  "refs": [
    "S1292",
    "S1283"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---

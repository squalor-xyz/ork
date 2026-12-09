---
{
  "id": 789,
  "title": "How does ork stop parallel slices that touch the same file from conflicting when main is merged in?",
  "status": "decided",
  "key": "wave.overlap-order-live",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S716: about five merge conflicts on 2026-11-29/30, each two slices appending to the same list (render_views_test.go, docs/design.md, docs/guide.md, cli.go usage). Option 1 would serialize most slices, since nearly every slice lists docs/design.md. Option 2 departs from the relay contract rule that a non-CHANGELOG conflict is the owner's. Left open for Jon (2026-11-30): throughput vs safety tradeoff.",
  "options": [
    {
      "label": "hold",
      "summary": "extend the adj 477 hold to every live run, so overlapping slices run in sequence"
    },
    {
      "label": "keep-both",
      "summary": "settleMerge merges append-only hunks (git merge-file --union) before pausing; the re-check catches bad merges"
    },
    {
      "label": "both",
      "summary": "hold on shared Files paths and union-merge files no slice lists"
    }
  ],
  "recommendation": {
    "label": "keep-both",
    "reasoning": "Every conflict so far was resolved by keeping both sides; Go breakage (a missing brace) fails the re-check; hold would serialize nearly all slices because they list docs/design.md."
  },
  "decision": "keep-both",
  "rationale": "Jon answered an interactive question, session 8d711f67, 2026-12-01: chose 'keep-both (Recommended)'.",
  "refs": [
    "S716"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1053,
  "title": "Which text color do the counts take on the two darker cell fills? Step 3 asks for white, and the diff follows it (`internal/relayreport/svggrid.go:46-52`). White on `#2b9a88` (1 landing) is 3.4:1 and on `#3fb8a5` (2 landings) 2.4:1, both under the usual 4.5:1 for small text. Black is about 6.1:1 and 8.6:1.",
  "status": "decided",
  "key": "ui.dashboard-week-grid-ink",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "Question: Which text color do the counts take on the two darker cell fills? Step 3 asks for white, and the diff follows it (`internal/relayreport/svggrid.go:46-52`). White on `#2b9a88` (1 landing) is 3.4:1 and on `#3fb8a5` (2 landings) 2.4:1, both under the usual 4.5:1 for small text. Black is about 6.1:1 and 8.6:1.\nOptions:\n1. ink-everywhere: black counts on all four fills, at least 6:1 on each\n2. as-specced: keep white on the two darker fills and black on the two lighter\nRecommend: 1 - a busy week is mostly cells of 1 and 2, and those are the hardest to read now",
  "decision": "Use black text on the two darker cell fills (contrast 6.1:1 and 8.6:1; docs/dashboard.md says text on a teal ground is black). Taken as the recommendation.",
  "rationale": "Answered in ork on 2026-12-07: Which text color do the counts take on the two darker cell fills? Step 3 asks for white, and the diff follows it (`internal/relayreport/svggrid.go:46-52`). White on `#2b9a88` (1 landing) is 3.4:1 and on `#3fb8a5` (2 landings) 2.4:1, both under the usual 4.5:1 for small text. Black is about 6.1:1 and 8.6:1.",
  "refs": [
    "S1505"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---

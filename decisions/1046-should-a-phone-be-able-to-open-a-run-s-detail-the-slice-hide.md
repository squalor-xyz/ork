---
{
  "id": 1046,
  "title": "Should a phone be able to open a run's detail? The slice hides both Run columns, and they hold the only buttons that open it, while adj 946 decided that a click on a run shows its role steps. CONFIRMED by reading the code.",
  "status": "decided",
  "key": "dashboard.phone-run-detail",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "The reviewer's report marks this owner finding as a blocker.\nEvidence: the click handler opens a run only from a `[data-run]` element (`internal/relayreport/dashboard.js:1199-1203`).\nThose elements exist only in the `opt` cells at `internal/relayreport/dashboard.html:70`, `internal/relayreport/dashboard.html:103` and `internal/relayreport/dashboard.js:850-852`.\nAt 600 px or less the detail is reachable only through a saved `#run=` link, or by choosing the run on a wider (landscape) view first.\nThe page still says \"A click on a run shows its role steps and timeline\" (`internal/relayreport/dashboard.html:105`). The implementer followed the spec here.\nQuestion: Should a phone be able to open a run's detail? The slice hides both Run columns, and they hold the only buttons that open it, while adj 946 decided that a click on a run shows its role steps. CONFIRMED by reading the code.\nOptions:\n1. slice-button: keep Run hidden, and make the Slice cell of both tables a `data-run` button with the same text\n2. show-run: take `opt` off the Run column of both tables, so the long run id shows on a phone\n3. accept: a phone in portrait cannot open run detail, and docs/dashboard.md says so\nRecommend: 1 - it keeps the drill-down of adj 946 and the five-column Steps answer useful, with no extra column and no text change",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-07: Should a phone be able to open a run's detail? The slice hides both Run columns, and they hold the only buttons that open it, while adj 946 decided that a click on a run shows its role steps. CONFIRMED by reading the code.",
  "refs": [
    "S1500"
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

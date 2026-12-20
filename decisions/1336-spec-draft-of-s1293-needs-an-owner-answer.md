---
{
  "id": 1336,
  "title": "Spec draft of S1293 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1293-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "S1293 is a second filing of adj 970. S1284 is done and delivered the text render. I recommend retiring S1293 as a duplicate rather than running it.\n\nTestPageText passed here. TestRenderCLIViews also passed while writing the dashboard fixtures to my temp directory, and I read the `dashboard-text` output.\n\nQuestion: S1293 repeats the finished S1284; retire it or give it the remaining gap?\nOptions:\n1. retire-duplicate: retire S1293 and change nothing; adj 977 already accepts that charts are not shown.\n2. trend-table: rescope S1293 so `dashboard-text` also prints the Trends day table that the page holds for readers without JavaScript.\n3. live-text: rescope S1293 to add a text fixture of the served dashboard page, which the UI pass now gets only as HTML source.\nRecommend: 1 - the proposal is delivered, and no finding in what I read asks for more.\nDecision key: ui.pass-dashboard-render-residual",
  "decision": "1 retire-duplicate",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1293"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

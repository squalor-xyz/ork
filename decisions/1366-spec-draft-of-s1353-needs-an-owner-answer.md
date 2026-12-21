---
{
  "id": 1366,
  "title": "Spec draft of S1353 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1353-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: S1353 duplicates the done slice S1352 (both from adj 991); what to do with it?\nOptions:\n1. Retire: retire S1353 as a duplicate of S1352. The fixture `dashboard-run-detail` already exists.\n2. Keep as verification: run only the Check commands above and close with no code change.\n3. Widen: name a gap in the existing fixture (for example a record with waits, fix rounds or gate retries) and spec it as new work.\nRecommend: 1 - the fixture, `RunDetailText` and the docs line exist and are covered by a test, so nothing is left to build.\nDecision key: tool-feedback.ork-aa119944-2\nadj check tool-feedback.ork-aa119944: decided as adj 991; proposed key tool-feedback.ork-aa119944-2.",
  "decision": "1 retire",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1353"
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

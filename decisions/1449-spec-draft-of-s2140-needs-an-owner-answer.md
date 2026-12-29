---
{
  "id": 1449,
  "title": "Spec draft of S2140 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2140-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "adj 1408 asked to \"first capture one real stream of each to confirm\". I found no local capture in the places I searched and could not make one in this read-only role, so the draft leaves that to the human check after landing.\n\nQuestion: How should ork stats --usage show the served model of local rounds?\nOptions:\n1. own-table: a separate local-models table (role, vendor, row model, served id, rounds), printed only when there are local rounds\n2. column: a served column in the main role, vendor and model table, which splits local rows by served id and shows \"-\" for cloud rows\n3. json-only: counts by served id appear only in --json, and the text is unchanged\nRecommend: 1 - it keeps today's table and its 80-column fit unchanged for cloud-only projects\nDecision key: ui.stats-served-model\n\nIf you pick json-only, TestStatsUsagePrintsServedModels should check the JSON and unchanged text instead, and the guide wording narrows to match.",
  "decision": "ui.stats-served-model: 1 own-table: a separate local-models table (role, vendor, row model, served id, rounds), printed only when there are local rounds.",
  "rationale": "Routine; delegate took the recommendation. Cloud-only output stays unchanged.",
  "refs": [
    "S2140"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

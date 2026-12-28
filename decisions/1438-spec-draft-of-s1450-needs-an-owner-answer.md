---
{
  "id": 1438,
  "title": "Spec draft of S1450 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1450-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "S1452's Not in this slice lists S1450 as a duplicate to retire once S1452 landed, and S1422 (adj 1401) and S1448 (adj 1433) were retired on that basis. Unlike those two decisions' stated case, the code still starts the UI pass on an empty diff after a refuted claim or on a tracking-only slice. I found this by reading the code; I ran no tests. The sections above cover that remaining case. If you choose Retire, do not approve them.\n\nQuestion: S1450 is listed as a duplicate of the landed S1452; fix the remaining empty-diff UI pass or retire it?\nOptions:\n1. Narrow fix: skip only the UI pass when no file outside the tracking paths changed; the reviewer still runs.\n2. Retire: retire S1450 as a duplicate of S1452 and accept a wasted UI pass in the two remaining cases.\nRecommend: 1 - the title's case still happens on these paths, and the fix is one condition and one test.\nDecision key: autopilot.s1450-draft",
  "decision": "1 Narrow fix: skip only the UI pass when no file outside the tracking paths changed; the reviewer still runs.",
  "rationale": "Routine; delegate took the recommendation. Read in internal/engine/states.go on main 2026-12-28: a refuted claim with an empty round goes to review, and the UI round starts there with no empty-diff check.",
  "refs": [
    "S1450"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---

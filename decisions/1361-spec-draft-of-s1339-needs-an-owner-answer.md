---
{
  "id": 1361,
  "title": "Spec draft of S1339 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1339-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: S1339 is already fixed by S1766; close it or keep it?\nOptions:\n1. Close as done: S1766 (2026-12-11) trimmed both fixtures and its tests guard the 64 KiB cap, so close S1339, S1295 and S1342 with no code.\n2. Add a brief warning: also make the UI brief warn about large dashboard renders, which would be new scope.\n3. Keep as verification only: land the spec as drafted, which runs the checks and changes nothing.\nRecommend: 1 - the fixtures are already under the cap and tested, and the UI brief's web dashboard section already says no TUI renders are expected.\nDecision key: ui.dashboard-render-size",
  "decision": "1 close as done",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1339"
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

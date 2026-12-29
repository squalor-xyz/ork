---
{
  "id": 1461,
  "title": "Spec draft of S2212 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2212-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "Question: What of the last autopilot pass survives a daemon restart?\nOptions:\n1. times-only: a new `auto-passed.json` holds only pass times; after a restart status shows the last pass time, without tracking, push, started, skipped or errors until the next pass.\n2. full-results: the file also holds each project's last result; after a restart status shows all of it as before.\nRecommend: 1 - the slice asks for the time, and a small file avoids making the internal result struct a stored format.\nDecision key: autopilot.pass-restart-state",
  "refs": [
    "S2212"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---

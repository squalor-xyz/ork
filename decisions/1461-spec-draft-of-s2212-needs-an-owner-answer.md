---
{
  "id": 1461,
  "title": "Spec draft of S2212 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2212-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: What of the last autopilot pass survives a daemon restart?\nOptions:\n1. times-only: a new `auto-passed.json` holds only pass times; after a restart status shows the last pass time, without tracking, push, started, skipped or errors until the next pass.\n2. full-results: the file also holds each project's last result; after a restart status shows all of it as before.\nRecommend: 1 - the slice asks for the time, and a small file avoids making the internal result struct a stored format.\nDecision key: autopilot.pass-restart-state",
  "decision": "times-only: a new auto-passed.json holds only pass times; the last results are not stored",
  "rationale": "The slice asks for the time, and a small file keeps the internal result struct from becoming a stored format (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S2212"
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

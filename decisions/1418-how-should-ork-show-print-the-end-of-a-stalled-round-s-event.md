---
{
  "id": 1418,
  "title": "How should ork show print the end of a stalled round's event stream?",
  "status": "decided",
  "key": "engine.local-events-bound",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-28",
  "context": "Question: How should ork show print the end of a stalled round's event stream?\nOptions:\n1. fit-show: set `localEventsBytes` to 48 << 10 instead of 256 << 10, so the whole exit log fits under the 64 KiB read cap; say 48 KiB in the Check acceptance and docs\n2. raise-cap: keep 256 KiB and raise the read cap for `-exit.txt` files to 320 KiB; add `internal/engine/report.go` to Files, with a test that `ReadReport` returns the last line of a full-size exit log\n3. file-only: keep 256 KiB and the 64 KiB read cap; the owner reads the exit log file in the run directory, and the spec, acceptance and docs say `ork show` prints only its start\nRecommend: 1 - smallest change, and `ork show` prints everything that was kept, including the last events\nDecision key: engine.local-events-bound",
  "options": [
    {
      "label": "fit-show",
      "summary": "set `localEventsBytes` to 48 << 10 instead of 256 << 10, so the whole exit log fits under the 64 KiB read cap; say 48 KiB in the Check acceptance and docs"
    },
    {
      "label": "raise-cap",
      "summary": "keep 256 KiB and raise the read cap for `-exit.txt` files to 320 KiB; add `internal/engine/report.go` to Files, with a test that `ReadReport` returns the last line of a full-size exit log"
    },
    {
      "label": "file-only",
      "summary": "keep 256 KiB and the 64 KiB read cap; the owner reads the exit log file in the run directory, and the spec, acceptance and docs say `ork show` prints only its start"
    }
  ],
  "recommendation": {
    "label": "fit-show",
    "reasoning": "smallest change, and `ork show` prints everything that was kept, including the last events"
  },
  "decision": "raise-cap",
  "rationale": "Same question as adj 1426: keep the 256 KiB of evidence and raise the read cap for exit logs. Recommendation taken by the orchestrator under Jon's standing delegation, session of 2026-12-28.",
  "refs": [
    "S2137"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1419,
  "title": "How should ork show print the whole stall log, given its 64 KiB read cap?",
  "status": "decided",
  "key": "exit-log.local-events-bound",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-28",
  "context": "Question: How should ork show print the whole stall log, given its 64 KiB read cap?\nOptions:\n1. shrink: set `localEventsBytes` to 60 KiB so the header and events fit under the cap; change \"256 KiB\" to \"60 KiB\" in Acceptance, the docs steps and the changelog text\n2. raise cap: keep 256 KiB and give `-exit.txt` files a larger read cap in `internal/engine/report.go`, adding that file and a test of the whole read to the slice\n3. disk only: keep 256 KiB on disk and let `ork show` print only the first 64 KiB; reword Acceptance and the changelog text to say the full log is read from the run directory\nRecommend: 1 - it keeps the newest events visible in `ork show` with no new files; `engine.ReadReport` keeps the first 64 KiB, so a 256 KiB log as specified would lose its end there\nDecision key: exit-log.local-events-bound",
  "options": [
    {
      "label": "shrink",
      "summary": "set `localEventsBytes` to 60 KiB so the header and events fit under the cap; change \"256 KiB\" to \"60 KiB\" in Acceptance, the docs steps and the changelog text"
    },
    {
      "label": "raise cap",
      "summary": "keep 256 KiB and give `-exit.txt` files a larger read cap in `internal/engine/report.go`, adding that file and a test of the whole read to the slice"
    },
    {
      "label": "disk only",
      "summary": "keep 256 KiB on disk and let `ork show` print only the first 64 KiB; reword Acceptance and the changelog text to say the full log is read from the run directory"
    }
  ],
  "recommendation": {
    "label": "shrink",
    "reasoning": "it keeps the newest events visible in `ork show` with no new files; `engine.ReadReport` keeps the first 64 KiB, so a 256 KiB log as specified would lose its end there"
  },
  "decision": "raise cap",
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

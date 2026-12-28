---
{
  "id": 1426,
  "title": "A 256 KiB event log will not print whole in `ork show`; how should the slice handle that?",
  "status": "decided",
  "key": "runs.exit-log-read-cap",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-28",
  "context": "Question: A 256 KiB event log will not print whole in `ork show`; how should the slice handle that?\nOptions:\n1. raise-read-cap: keep 256 KiB; `ReadReport` reads `-exit.txt` files up to 512 KiB, so `ork show RUN NAME` prints the whole log. Adds `internal/engine/report.go` and a case in `internal/engine/readreport_test.go` asserting that an exit log over 64 KiB reads back whole\n2. fit-under-cap: set `localEventsBytes` to 48 KiB so the whole exit log stays under today's 64 KiB; no reader change, less evidence kept\n3. disk-only: keep 256 KiB on disk and leave the reader alone; `ork show` prints only the first 64 KiB, and you open the file to see the end of the stream\nRecommend: 1 - it keeps the evidence and meets the acceptance line that `ork show` prints the redacted end of the stream\nDecision key: runs.exit-log-read-cap",
  "options": [
    {
      "label": "raise-read-cap",
      "summary": "keep 256 KiB; `ReadReport` reads `-exit.txt` files up to 512 KiB, so `ork show RUN NAME` prints the whole log. Adds `internal/engine/report.go` and a case in `internal/engine/readreport_test.go` asserting that an exit log over 64 KiB reads back whole"
    },
    {
      "label": "fit-under-cap",
      "summary": "set `localEventsBytes` to 48 KiB so the whole exit log stays under today's 64 KiB; no reader change, less evidence kept"
    },
    {
      "label": "disk-only",
      "summary": "keep 256 KiB on disk and leave the reader alone; `ork show` prints only the first 64 KiB, and you open the file to see the end of the stream"
    }
  ],
  "recommendation": {
    "label": "raise-read-cap",
    "reasoning": "it keeps the evidence and meets the acceptance line that `ork show` prints the redacted end of the stream"
  },
  "decision": "raise-read-cap",
  "rationale": "Keeps the evidence and makes ork show print the end of the stream. Recommendation taken by the orchestrator under Jon's standing delegation, session of 2026-12-28.",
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

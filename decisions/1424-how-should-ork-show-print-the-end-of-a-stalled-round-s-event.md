---
{
  "id": 1424,
  "title": "How should ork show print the end of a stalled round's event log, given its 64 KiB read cap?",
  "status": "decided",
  "key": "runs.exit-log-size",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-28",
  "context": "Question: How should ork show print the end of a stalled round's event log, given its 64 KiB read cap?\nOptions:\n1. raise-cap: keep the 256 KiB events bound and let `ReadReport` read `-exit.txt` files up to 512 KiB; add `internal/engine/report.go` to Files, plus a test that the last line of a log over 64 KiB is returned\n2. lower-bound: set `localEventsBytes` to 48 KiB so the whole exit log fits under the 64 KiB cap; change \"256 KiB\" to \"48 KiB\" in the Implement, Check and docs text\n3. as-written: keep 256 KiB on disk and leave the reader alone; `ork show` prints only the first 64 KiB, so reword the Acceptance to say the end is read from the file in the run directory\nRecommend: 1 - it keeps the most evidence from a stall and makes the Acceptance line true with a small change\nDecision key: runs.exit-log-size",
  "options": [
    {
      "label": "raise-cap",
      "summary": "keep the 256 KiB events bound and let `ReadReport` read `-exit.txt` files up to 512 KiB; add `internal/engine/report.go` to Files, plus a test that the last line of a log over 64 KiB is returned"
    },
    {
      "label": "lower-bound",
      "summary": "set `localEventsBytes` to 48 KiB so the whole exit log fits under the 64 KiB cap; change \"256 KiB\" to \"48 KiB\" in the Implement, Check and docs text"
    },
    {
      "label": "as-written",
      "summary": "keep 256 KiB on disk and leave the reader alone; `ork show` prints only the first 64 KiB, so reword the Acceptance to say the end is read from the file in the run directory"
    }
  ],
  "recommendation": {
    "label": "raise-cap",
    "reasoning": "it keeps the most evidence from a stall and makes the Acceptance line true with a small change"
  },
  "decision": "raise-cap",
  "rationale": "Same question as adj 1426. Recommendation taken by the orchestrator under Jon's standing delegation, session of 2026-12-28.",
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

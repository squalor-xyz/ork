---
{
  "id": 1133,
  "title": "Cap the approval hook's deny reason like the command?",
  "status": "decided",
  "key": "runrec.denied-reason-cap",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "Question: Cap the approval hook's deny reason like the command?\nOptions:\n1. CAP: keep at most 200 characters, as `Command` is, with `...` when cut\n2. UNCAPPED: store and show the reason whole\nRecommend: 1 - a policy reason can quote a whole path or a whole Bash token, and the run record keeps those unscrubbed (docs/state.md says a recorded command can hold secrets). The command is already capped at 200 characters.\nDecision key: runrec.denied-reason-cap",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-10: Cap the approval hook's deny reason like the command?",
  "refs": [
    "S1731"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---

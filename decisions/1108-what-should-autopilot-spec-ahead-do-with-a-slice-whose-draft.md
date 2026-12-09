---
{
  "id": 1108,
  "title": "What should autopilot spec-ahead do with a slice whose draft question record is decided or closed?",
  "status": "decided",
  "key": "launch.autopilot-draft-answers",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "When the autopilot files a draft question under `autopilot.ID-draft` and the owner decides it, the pass has no way to use that answer. Today it redrafts every pass and pays each time (change-now 1).\nQuestion: What should autopilot spec-ahead do with a slice whose draft question record is decided or closed?\nOptions:\n1. Skip until owner: any existing record skips the slice (the refill rule in autorefill.go); the owner runs ork spec draft ID --answer.\n2. Fold decided answer: the pass redrafts once with the decision text as the answer and applies it; closed records skip.\n3. Redraft each pass: keep the current behavior, one paid draft per pass per such slice.\nRecommend: 1 - it stops the recurring spend now and matches refill; option 2 can be a later item once the answer plumbing exists.\nDecision key: launch.autopilot-draft-answers",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-09: What should autopilot spec-ahead do with a slice whose draft question record is decided or closed?",
  "refs": [
    "S1619"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---

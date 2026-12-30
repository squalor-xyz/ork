---
{
  "id": 1233,
  "title": "Should autopilot redraft a slice whose draft question is decided, superseding adj 1108 for that case?",
  "status": "decided",
  "key": "launch.autopilot-draft-answers-2",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Should autopilot redraft a slice whose draft question is decided, superseding adj 1108 for that case?\nOptions:\n1. redraft-decided: the pass redrafts and spec-checks a decided slice; open and closed questions still skip.\n2. keep-skip: adj 1108 stands, the owner keeps running `ork spec draft ID --answer`, and this slice is dropped.\nRecommend: 1 - the answer is already in adj, so the hand step adds no decision.\nDecision key: launch.autopilot-draft-answers-2\nadj check launch.autopilot-draft-answers: decided as adj 1108; proposed key launch.autopilot-draft-answers-2.",
  "decision": "redraft-decided: the pass redrafts and spec-checks a decided slice; open and closed questions still skip.",
  "rationale": "Answered in ork on 2026-12-16: Should autopilot redraft a slice whose draft question is decided, superseding adj 1108 for that case? (S1954)",
  "narrowed_by": [
    {
      "id": 1485,
      "scope": "autopilot redrafts only when a decided answer is not the recommended option"
    }
  ],
  "refs": [
    "S1954"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1485: autopilot redrafts only when a decided answer is not the recommended option"
    }
  ]
}
---

---
{
  "id": 1146,
  "title": "Should `projects set --feedback-for` be refused while the project has unfinished runs?",
  "status": "decided",
  "key": "registry.feedback-for-busy",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-11",
  "decided_at": "2026-12-11",
  "context": "Question: Should `projects set --feedback-for` be refused while the project has unfinished runs?\nOptions:\n1. keep: leave it in the busy list, as specced\n2. drop: remove it from `fieldsReadByARun`, because `toolProject` reads the registry live at each filing\nRecommend: 2 - the busy guard protects nothing and blocks the [AFTER LAND] command while slicer-go has a run open\nDecision key: registry.feedback-for-busy",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-11: Should `projects set --feedback-for` be refused while the project has unfinished runs?",
  "refs": [
    "S1763"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---

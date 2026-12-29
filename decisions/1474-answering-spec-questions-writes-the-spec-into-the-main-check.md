---
{
  "id": 1474,
  "title": "Answering spec questions writes the spec into the main checkout and then carves at once, so the uncommitted spec now always blocks that carve. What should happen?",
  "status": "decided",
  "key": "filing.carve-after-answer",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: Answering spec questions writes the spec into the main checkout and then carves at once, so the uncommitted spec now always blocks that carve. What should happen?\nOptions:\n1. show-error: the answers are recorded and the carve shows the error; the owner commits and pushes, then runs the spec check again\n2. commit-first: ork commits and pushes the tracking files before it carves after an answer\nRecommend: 1 - it follows adj 1324 and adds no new automatic commit of the owner's tracking files\nDecision key: filing.carve-after-answer",
  "decision": "show-error: the answers are recorded and the carve shows the error; the owner commits and pushes, then runs the spec check again",
  "rationale": "Answered by Claude as Jon's delegate (standing delegation for routine questions, orchestrator session 2026-12-29), taking the recommendation; ork spec draft --answer recorded it as Jon's own answer. Answered in ork on 2026-12-29: Answering spec questions writes the spec into the main checkout and then carves at once, so the uncommitted spec now always blocks that carve. What should happen? (S2100)",
  "refs": [
    "S2100"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    },
    {
      "date": "2026-12-29",
      "event": "amend",
      "note": "rationale",
      "was": {
        "rationale": "Answered in ork on 2026-12-29: Answering spec questions writes the spec into the main checkout and then carves at once, so the uncommitted spec now always blocks that carve. What should happen? (S2100)"
      }
    }
  ]
}
---

---
{
  "id": 1505,
  "title": "Spec draft of S1531 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1531-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat reply, orchestrator session, 2026-12-31",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Is the parent-based sliver routing of adj 1041 still wanted?\nContext: adj 1414, 1475 and 1484 came after adj 1041. They send all slivers to the local rows first and leave terra as the last resort. S1543 repeats this slice.\nOptions:\n1. retire: Supersede adj 1041, retire S1531 and S1543, and change no code.\n2. ork-rule: Add an ork rule where only slivers of a well-specified S/1, S/2 or M/1 parent start local and others start on a cloud row; this narrows adj 1414 and 1475.\nRecommend: 1 - the later decisions already send all slivers local first, so a parent rule would only take work away from the local model.\nDecision key: tool-feedback.ork-17f310e8-2\nadj check tool-feedback.ork-17f310e8: decided as adj 1041; proposed key tool-feedback.ork-17f310e8-2.",
  "decision": "tool-feedback.ork-17f310e8-2: 1 - retire",
  "rationale": "Jon answered 'yes' (orchestrator session, 2026-12-31): adj 1414, 1475 and 1484 already send all slivers to local first. Replaces adj 1041.",
  "supersedes": [
    1041
  ],
  "refs": [
    "S1531"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    },
    {
      "date": "2026-12-31",
      "event": "supersede",
      "note": "supersedes 1041"
    }
  ]
}
---

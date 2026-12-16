---
{
  "id": 1258,
  "title": "A question that was held on an auto-on project, and whose project is then switched off, is never notified. Should switching the project off send it now?",
  "status": "decided",
  "key": "questions.auto-off-notify",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: A question that was held on an auto-on project, and whose project is then switched off, is never notified. Should switching the project off send it now?\nOptions:\n1. [change] Notify on switch-off: when a project goes from auto on to auto off, send `question` for each of its open questions that the pass has not sent.\n2. [keep] Keep the gap: an auto-off project notifies only when a run pauses, as today; open questions stay visible in `ork status`.\nRecommend: 2 - status still lists every open question of an auto-off project, and a switch-off notice would be a new event that the brief does not ask for.\nDecision key: questions.auto-off-notify",
  "decision": "Option 2, keep the gap: switching a project's auto off sends nothing new; its open questions stay visible in ork status (adj 1251: auto-off projects notify as today).",
  "rationale": "Answered in ork on 2026-12-16: A question that was held on an auto-on project, and whose project is then switched off, is never notified. Should switching the project off send it now?",
  "refs": [
    "S1985"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

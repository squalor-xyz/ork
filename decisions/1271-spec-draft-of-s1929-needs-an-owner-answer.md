---
{
  "id": 1271,
  "title": "Spec draft of S1929 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1929-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "A pass handles the auto-on projects one after another. Marking only the project being worked on would leave the ones still waiting at \"no pass yet\", or at their old pass time. The Why reports that symptom for every auto-on project, but its scope line says \"while a project's pass is running\".\n\nQuestion: Which projects show \"pass in progress\" during a full autopilot pass?\nOptions:\n1. current-only: only the project whose steps are running now, with the time its turn started; waiting projects look as they do today.\n2. all-pending: every project in the pass that has no result from it yet, with the time the whole pass started.\nRecommend: 2 - after a daemon restart, no project in the running pass would look like the timer never ran, which is the reported problem.\nDecision key: autopilot.pass-progress",
  "decision": "autopilot.pass-progress = 2, all-pending: every project in the pass that has no result from it yet shows pass in progress, with the time the whole pass started.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16); it fixes the reported symptom for every auto-on project.",
  "refs": [
    "S1929"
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

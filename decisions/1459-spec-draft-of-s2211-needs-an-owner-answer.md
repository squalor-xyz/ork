---
{
  "id": 1459,
  "title": "Spec draft of S2211 needs an owner answer",
  "status": "open",
  "key": "autopilot.s2211-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "Question: What command sets the local size trial?\nOptions:\n1. one-flag: `ork projects set NAME --local-trial M:3`; an empty value clears it\n2. two-flags: `ork projects set NAME --local-trial-size M --local-trial-runs 3`; 0 runs clears it\n3. own-command: `ork trial local NAME --size M --runs 3`, with its own clear form\nRecommend: 1 - it follows the other project settings and sets size and count together\nDecision key: roles.local-model.trial-command\n\nQuestion: Where is the trial's remaining count kept?\nOptions:\n1. derived: the registry keeps size, number of runs and when it was set; runs left are counted from the marked run records\n2. stored: the registry keeps the runs left, and the daemon lowers it when an implementer starts\nRecommend: 1 - runs never write the registry, and a count change cannot make other starts fail as \"plan changed\"; setting the trial again starts a fresh count\nDecision key: roles.local-model.trial-count\n\nQuestion: Which command shows the trial result?\nOptions:\n1. stats-trial: a separate read, `ork stats [PROJECT] --trial`\n2. score-section: a trial section added to `ork stats --score`\nRecommend: 1 - the trial columns (escalation, tokens, context) differ from the score tables, and the score output stays unchanged\nDecision key: roles.local-model.trial-report",
  "refs": [
    "S2211"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---

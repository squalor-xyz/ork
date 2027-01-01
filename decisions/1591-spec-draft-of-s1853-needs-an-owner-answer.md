---
{
  "id": 1591,
  "title": "Spec draft of S1853 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1853-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How does ork know that an implementer hit the same sandbox block twice?\nRoutine: yes\nOptions:\n1. Report line: the implementer writes `Blocked: COMMAND | ERROR`, and the same command in any two implementer rounds of the run is the same block\n2. Error match: ork searches report prose for known sandbox error texts (such as \"operation not permitted\") and compares them between rounds\n3. Consecutive only: the same report line as option 1, but it counts only when two rounds in a row report the command\nRecommend: 1 - it is read by code like `Test run:`, and it does not depend on error wording that changes between rounds\nDecision key: engine.blocked-report\n\nQuestion: Where does ork send a step that was blocked twice?\nOptions:\n1. New pause: ork pauses before the fix round with a new pending kind `blocked`, and the owner or outer session does the step and runs `ork retry` with a note\n2. Rounds pause: ork reuses the `rounds` pause with a reason that names the block, so there is no new kind but a retry also grants more rounds\n3. ork runs it: ork runs the blocked command outside the sandbox itself, which reverses the Check-rows-only limit of adj 1213\nRecommend: 1 - it stops the wasted round, widens nothing, and autopilot does not retry it by itself as it does an `error` pause\nDecision key: engine.blocked-step",
  "refs": [
    "S1853"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---

---
{
  "id": 1630,
  "title": "Spec draft of S1921 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1921-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How does a local implementer ask for help?\nRoutine: yes\nOptions:\n1. Help section: a separate `## Help needed` report section goes to the helper, and `## Owner needed` still goes to you.\n2. Helper first: every local `## Owner needed` question goes to haiku first, and to you only when haiku cannot answer.\n3. Live command: a new `ork api help` command answers inside the running local session, with no stop.\nRecommend: 1 - it keeps owner decisions with the owner and matches the title's stop and feed back flow.\nDecision key: engine.local-help-ask\n\nQuestion: Which model answers a local implementer's help request?\nRoutine: yes\nOptions:\n1. Fixed haiku: claude haiku at effort high, set in ork's code.\n2. First cloud row: the first cloud row of the run's implementer lineup, which is haiku for small pieces but sonnet for size L.\n3. Matrix role: a new help role in the role matrix, which also needs a change in slicer.\nRecommend: 1 - the title names haiku, and it needs no change in another repository.\nDecision key: roles.local-help-model\n\nQuestion: How many helps does a local round get, and what happens after?\nRoutine: yes\nOptions:\n1. One, then next row: a second request is an error exit, so the next lineup row takes the round or the run stops.\n2. Two, then next row: the same with two helps for each round.\n3. One, then owner: a second request pauses the run with that question for you.\nRecommend: 1 - it bounds the cost and reuses the existing local fallback.\nDecision key: engine.local-help-limit",
  "decision": "engine.local-help-ask: 1 - Help section\nroles.local-help-model: 1 - Fixed haiku\nengine.local-help-limit: 1 - One, then next row",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1921 needs an owner answer",
  "refs": [
    "S1921"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---

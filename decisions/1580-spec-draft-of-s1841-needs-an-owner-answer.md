---
{
  "id": 1580,
  "title": "Spec draft of S1841 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1841-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should a new ork api subcommand be kept from landing with no CLI render?\nRoutine: yes\nContext: The title allows either a fixture that shows the output or a brief that names one to add.\nOptions:\n1. Guard test: a test requires every ork api subcommand to appear in an api or api-* fixture, and the five missing ones are added now.\n2. Brief text: the brief for a branch that adds a subcommand names the api fixture to extend, with no test and no backfill.\n3. Both: the guard test and backfill, plus the brief sentence.\nRecommend: 1 - the check is deterministic, runs in `go test ./...` and needs no prompt text or role attention.\nDecision key: cli.api-render-coverage",
  "decision": "cli.api-render-coverage: 1 - Guard test",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1841 needs an owner answer",
  "refs": [
    "S1841"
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

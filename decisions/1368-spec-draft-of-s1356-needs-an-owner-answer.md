---
{
  "id": 1368,
  "title": "Spec draft of S1356 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1356-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: What should S1356 deliver, given that adj 1029 and S1329 already admit env-prefixed Check lines?\nOptions:\n1. Pin and close: add the two regression tests, fix only a failure they expose, and add no new feature. The mechanism already exists.\n2. Say why it was not admitted: when the hook denies an env-prefixed cited token, the denial names the reason (not a Claude vendor, refused env name, a `,()*` character in the line, or a rest the role cannot run).\n3. Parity wrapper: add an `ork api` command that runs the Check line for the implementer, so the sandbox needs no env-prefix entry. This is a new component and a new grant.\nRecommend: 1 - the mechanism and its tests exist, and the S27 cause cannot be reproduced from the tree. Options 2 and 3 add scope for a failure that may already be fixed.\nDecision key: launch.check-env-prefix",
  "decision": "1 pin and close",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1356"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---

---
{
  "id": 1075,
  "title": "Does a launch override of the reviewer also drop the fix-round gate row?",
  "status": "decided",
  "key": "relay.gate-fix-reviewer-override",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Question: Does a launch override of the reviewer also drop the fix-round gate row?\nOptions:\n1. override drops it: a reviewer override removes the `gate-fix` chain, so every gate runs on the override rows, as adj 820 does for the gate chain\n2. fix row stays: gates after a fix round still run on the `gate-fix` row first, then on the override rows\nRecommend: 1 - adj 820 says a reviewer override replaces the gate's chain, and this is the gate's chain after a fix round\nDecision key: relay.gate-fix-reviewer-override\nContext: Implement step 4 builds `chains[gate-fix]` from the matrix. The override code in `internal/daemon/runs.go` replaces only the reviewer and gate chains, so the spec as written gives option 2 without saying so. For option 1, delete `chains[engine.LineupGateFix]` on a reviewer override and add a daemon test for it.\nFinding: changing `currentEntry`'s signature also touches `internal/engine/states.go` (the implementer call in `gate`, which passes `rec.Round`) and calls in `architect_test.go`, `engine_test.go`, `escalation_test.go`, `fallback_test.go`, `gateincode_test.go` and `watchdog_test.go` under `internal/engine`. Add these to Files.\nFinding: the launcher filter in `internal/daemon/runs.go` refuses the whole plan when any chain has no available launcher. A `gate-fix` chain left empty that way should be dropped with the launcher note, so the gates run on the Gate rows.\nFinding: in `docs/design.md` the S1552 text now starts \"*Proposed* (S1552\" and ends \"A fix-round gate stays a model call, and its row is open as adj 1052.\" Rewrite that last clause rather than only extending it, because adj 1052 is decided.\nFinding: drop the *proposed* marker from the new text in `docs/design.md` and `docs/state.md` that cites decided adj 1052 and adj 1062, including the Check criterion that asks for it.",
  "decision": "override drops it: a reviewer override removes the `gate-fix` chain, so every gate runs on the override rows, as adj 820 does for the gate chain",
  "rationale": "Answered in ork on 2026-12-08: Does a launch override of the reviewer also drop the fix-round gate row? (S1586)",
  "refs": [
    "S1586"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---

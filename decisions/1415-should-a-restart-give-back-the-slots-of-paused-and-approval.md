---
{
  "id": 1415,
  "title": "Should a restart give back the slots of paused and approval-waiting local runs?",
  "status": "decided",
  "key": "roles.local-model.restart-slot",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Context, not a question: approval of a v12, split or sliver local run waits for a local slot, because its finish step is an implementer round and that round takes a slot like any role. A plain v13 approval takes none. The acceptance says approval does not wait for a slot, so that part is open too. It is not changed here. Options: (1) [keep] leave it, approval waits in order like other local roles; (2) [change] store the finish round as a waiting resume, so approve returns at once (a follow-up, larger change). I recommend (1): the finish step is a local model run and needs a slot; v13 approvals already take none.\n\nQuestion: Should a restart give back the slots of paused and approval-waiting local runs?\nOptions:\n1. [change] Free on restart: recovery skips the reservation for awaiting-approval and paused runs, as adj 1341 does at run time (`internal/daemon/runs.go` recoverRuns, the TryReserveLocal call).\n2. [keep] Keep: a recovered paused local run holds its slot until it is answered, retried or stopped.\nRecommend: 1 - adj 1341 frees the slot during waits and pauses; a restart otherwise re-takes it and can block queued local runs.\nDecision key: roles.local-model.restart-slot",
  "decision": "1 (change): free on restart. Recovery skips the local slot reservation for awaiting-approval and paused runs, consistent with adj 1341. On the approval-wait note: keep as is; a finish round is a local model run and needs a slot. (Recommendations taken by the orchestrator under Jon's standing delegation, 2026-12-27.)",
  "rationale": "Answered in ork on 2026-12-27: Should a restart give back the slots of paused and approval-waiting local runs?",
  "refs": [
    "S2139"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---

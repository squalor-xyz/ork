---
{
  "id": 1465,
  "title": "Spec draft of S1480 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1480-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: What does ork do when the checks are red on the trial merge of main?\nOptions:\n1. card: ask for approval as now, with the red trial and its log named on the approval card and no autopilot approval; approving lands, and the landing's existing fix round repairs it. This adds a card field and a card line in the TUI.\n2. fix-first: ork commits the slice, merges main into its branch and runs an implementer fix round, checks and gate before asking. This commits before approval and the finish step, which changes adj 81.\n3. pause: the run stops in Needs you with the failing log, and no approval is offered. This needs a defined way for ork retry to continue.\nRecommend: 1 - it writes nothing to the branch, keeps adj 81 and reuses the landing fix round; the cost is that the fix comes after a first approval.\nDecision key: checks.trial-red\n\nQuestion: What does ork show when the trial merge conflicts or cannot be built?\nOptions:\n1. say-so: ask for approval, with a card line that says the trial did not run and why; the landing handles the conflict as now.\n2. silent: ask for approval as now and record nothing on the card.\n3. pause: the run stops in Needs you until the owner resolves the conflict.\nRecommend: 1 - the owner knows the merged tree was not checked, and the landing already resolves some conflicts by itself.\nDecision key: checks.trial-conflict",
  "decision": "checks.trial-red = card: ask for approval as now, with the red trial and its log named on the card and no autopilot approval; checks.trial-conflict = say-so: ask for approval with a card line that says the trial did not run and why",
  "rationale": "Writes nothing to the branch, keeps adj 81 and reuses the landing fix round; the owner knows when the merged tree was not checked (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S1480"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---

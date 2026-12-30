---
{
  "id": 1491,
  "title": "Spec draft of S2228 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2228-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: Should ork publish a feedback entry by itself when a second run reports it?\nContext: Today ork only stages entries, and the owner publishes each with `ork feedback accept` (adj 1315, which rejected automatic publishing). The drafted steps add the run count and the guidance, and publish nothing. Option 1 needs a redraft with publish steps, and the slice may grow to size M.\nOptions:\n1. Publish at two runs: ork commits and pushes the slice when the second distinct run reports it, and a single report waits for the owner\n2. Owner accepts: ork only shows the run count, the owner publishes by hand, and the two-run rule is guidance\n3. Batch command: ork adds one owner-run command that publishes every entry with two or more runs\nRecommend: 1 - the slice says a single report can still be filed by hand, which implies repeated ones are filed without that step; it narrows adj 1315\nDecision key: feedback.repeat-publish\n\nQuestion: Which reports count as different runs?\nRoutine: yes\nContext: A spec check has no run id. Entries from slicer's feedback log, and most `ork feedback` entries, have none either. The drafted steps count ork run ids, which every option includes.\nOptions:\n1. Run ids only: only reports that carry an ork run id count\n2. Runs and spec checks: a spec check of a different set of items also counts as a run\n3. Every source: spec checks, feedback log entries and hand-filed reports also count\nRecommend: 2 - spec checks are separate agent runs that report feedback, while log and hand-filed entries do not show an independent run\nDecision key: feedback.repeat-runs",
  "decision": "feedback.repeat-publish: 2 - Owner accepts\nfeedback.repeat-runs: 2 - Runs and spec checks",
  "rationale": "Publishing: Jon picked 'No, I accept'. Run identity: routine, recommended option, under standing delegation (session 2026-12-30).",
  "refs": [
    "S2228"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---

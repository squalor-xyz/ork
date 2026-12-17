---
{
  "id": 1303,
  "title": "Spec draft of S2077 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2077-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The answer also settles the exact wording of Failing tests and Implement step 1. If the chosen option runs a slicer command, add a `go -C DIR test -run TestLaunchTrackingRenderFailurePausesSetup ./internal/engine` entry to Check.\n\nQuestion: How should a new worktree get roadmap renders that match its index?\nOptions:\n1. render-worktree: run slicer render in the new worktree's project folder at setup and commit any change on the slice branch; main is left as it is\n2. commit-renders: render main, then commit ROADMAP.md and ROADMAP.html with the index; the log stays uncommitted\n3. commit-renders-and-log: as option 2, and also commit .slicer/log.jsonl with the index\nRecommend: 1 - it renders from the files the worktree really holds, while a render of main can include other items' slice edits that stay uncommitted (adj 483)\nDecision key: launch.stale-renders",
  "decision": "Option 1, render-worktree: run slicer render in the new worktree's project folder at setup and commit any change on the slice branch; main is left as it is.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S2077"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---

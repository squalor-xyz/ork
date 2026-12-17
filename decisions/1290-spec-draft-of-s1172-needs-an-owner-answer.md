---
{
  "id": 1290,
  "title": "Spec draft of S1172 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1172-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The sections above cover what both questions share: a note based on file paths that leaves the render request as it is. A path rule alone does not catch the reported S1099 case, because that diff changed comments in non-test TUI source files. Picking option 1 in either question needs more tests and Implement steps.\n\nQuestion: Should a comment-only change in TUI source count as unchanged render code?\nOptions:\n1. ignore-comments: compare Go tokens of each changed TUI source file with the merge base using the standard library's go/scanner, so a comment-only change still gets the note\n2. paths-only: any change to a non-test .go file under internal/tui counts as a render code change\nRecommend: 1 - it is the case that was reported, and a paths-only rule would have stayed silent on it\nDecision key: brief.tui-unchanged-comments\n\nQuestion: When the TUI views are unchanged, should the UI pass still render them?\nOptions:\n1. skip-tui: the note tells the role to write no TUI renders, and the TUI render request leaves the brief\n2. note-only: the note states that the views are unchanged, and the render request stays as it is\nRecommend: 2 - the title asks only for the brief to say so, and a path check cannot rule out a view change that comes from a package the TUI imports\nDecision key: brief.tui-unchanged-renders",
  "decision": "brief.tui-unchanged-comments = 1, ignore-comments, using go/scanner; brief.tui-unchanged-renders = 2, note-only: the render request stays as it is.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1172"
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

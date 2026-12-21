---
{
  "id": 1399,
  "title": "Tool feedback (feature, ork): for .NET slices, give a ready command that runs a named test class with -c Release --no-bu",
  "status": "open",
  "key": "tool-feedback.ork-a7906291",
  "created": "2026-12-21",
  "context": "Proposal: for .NET slices, give a ready command that runs a named test class with -c Release --no-build, since the default Debug configuration has no build output in the worktree\nRole: reviewer\nRun: ork-20261218-184553-746dd1ab\nProject: prism\nItem: S110\nEvidence: the brief's .NET recipe has no -c flag, and ork's own check builds only Release\nRe-asked 2026-12-21: first asked 2026-12-18 as adj 1327 on one PC, under an ID another PC had already used.",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "refs": [
    "S2091"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    }
  ]
}
---

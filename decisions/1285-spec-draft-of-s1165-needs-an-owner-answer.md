---
{
  "id": 1285,
  "title": "Spec draft of S1165 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1165-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The title asks ork to name `../slicer/src/slicer` and `../slicer/docs` when a slice says \"Port X.py\". Naming paths the slice does not cite would reverse adj 1240, which chose cited paths only and noted that an uncited file such as `vcs.py` would be missed. The five sections above are written for an advisory line with no new grant. Options 2 and 3 would need them redone.\n\nQuestion: What should S1165 do when a slice says \"Port X.py\" but cites no path to that file?\nOptions:\n1. Flag it: the spec check brief lists the bare name as not found, with no new grant, so adj 1240 stands\n2. Project setting: a per-project list of reference directories that ork searches for X.py and grants read-only, which supersedes adj 1240\n3. Close: the cited-path grant from S1110 is enough, and slice authors cite the full path\nRecommend: 1 - it surfaces the remaining gap with a small change and keeps the owner's cited-paths-only decision\nDecision key: roles.ported-name-refs",
  "decision": "roles.ported-name-refs = 1, flag it: the spec check brief lists a bare ported file name as not found, with no new grant, so adj 1240 stands.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1165"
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

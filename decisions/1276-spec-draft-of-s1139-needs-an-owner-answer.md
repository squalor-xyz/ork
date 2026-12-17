---
{
  "id": 1276,
  "title": "Spec draft of S1139 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1139-draft-2",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Context: adj 1275 settles how names pair, but not which Python files ork searches. In the slicer-go case the Python source is presumably outside the worktree. ork already works out which outside paths a slice cites (`runCitedPaths`, `internal/engine/citedpaths.go`). I did not check whether slicer-go S10 cited `vcs.py`. The draft also assumes two things you can overrule: the result is an advisory section for the reviewer and gate, and only dropped characters are reported.\n\nQuestion: Which Python files does ork search for source regexps?\nOptions:\n1. cited: the .py files the slice cites, and the .py files directly in a cited directory; needs no setup, but a slice that cites no Python source is not checked.\n2. project-setting: a new per-project config value names the Python source directory, searched recursively; covers every slice, but adds a setting to set and keep current.\n3. cited-then-setting: use the cited files, and fall back to the project setting when a slice cites none; widest coverage, with two rules to build and explain.\nRecommend: 1 - it reuses the cited paths ork already reads and adds no config.\nDecision key: brief.regex-port-sources",
  "decision": "brief.regex-port-sources = 1, cited: search the .py files the slice cites and the .py files directly in a cited directory; a slice that cites no Python source is not checked. No new setting.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1139"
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

---
{
  "id": 1282,
  "title": "Spec draft of S1158 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1158-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "S1020's Implement wrote the reads as `symbolic-ref --short HEAD`, `merge-base BASE HEAD` and `e.mergeBase`, with no `git` prefix. The draft as written matches only `git ...` spans, so it would not have flagged the reported case unless the first question widens it.\n\nQuestion: How does the check know a slice adds a call to a git command?\nOptions:\n1. git spans only: match backticked `git ...` commands, as Command reply sequences does; misses the S1020 wording.\n2. also bare subcommands: also match a backticked span whose first word is the counted subcommand, such as `merge-base BASE HEAD`; catches S1020 with slightly more noise.\n3. also Go helpers: also match names such as `e.mergeBase` by parsing production code for the git commands each function runs; widest, with the most code.\nRecommend: 2 - it catches the reported case without analyzing production code.\nDecision key: spec.call-count-trigger\n\nQuestion: Which git commands does the check cover?\nOptions:\n1. any subcommand: flag tests that count whichever git subcommand Implement names.\n2. two reads only: flag only `symbolic-ref` and `merge-base`, the two in the title; less noise, but other counted commands are missed.\nRecommend: 1 - the title's two commands read as examples, and the list is advisory.\nDecision key: spec.call-count-commands\n\nQuestion: Where do the findings appear in the spec-check brief?\nOptions:\n1. own section: a new Command call counts section with its own advice about expected counts.\n2. shared section: add the lines to Command reply sequences and widen its advice to cover counts.\nRecommend: 1 - the fix differs (change an expected count, not the replies), and the existing text stays unchanged.\nDecision key: spec.call-count-section",
  "decision": "spec.call-count-trigger = 2, also bare subcommands; spec.call-count-commands = 1, any subcommand; spec.call-count-section = 1, own section.",
  "rationale": "Recommended options, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1158"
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

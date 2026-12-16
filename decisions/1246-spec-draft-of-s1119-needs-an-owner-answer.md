---
{
  "id": 1246,
  "title": "Spec draft of S1119 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1119-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: What python3 access does an implementer get for a slice whose Check runs a generator script?\nThis widens the allowlist. It matters for Claude implementers and parts, which run under an allowlist. In every granting option the implementer can edit a script and then run it.\nOptions:\n1. exact-line: allow only the exact python3 command each Check line names, for that run only\n2. script-any-args: allow python3 on each script the Check names with any arguments, for that run only\n3. preset-wide: add `Bash(python3 *)` to the implementer presets, for every slice\n4. no-grant: change no allowlist; document `ork projects set --allow` for the project that needs it\nRecommend: 1 - narrowest grant that covers the reported case, and the owner sees the command when approving the Check\nDecision key: launch.implementer-python-generator\n\nQuestion: When does a generator script count as committed?\nThis applies if a python3 grant is added from Check lines (options 1 or 2 above).\nOptions:\n1. at-base: the script must be in the run's base commit, so a script the slice itself creates gets no grant\n2. in-worktree: any script the Check names inside the worktree counts, including one the implementer writes in this slice\nRecommend: 1 - matches the title's \"committed\" and only runs a script that already landed, though the implementer can still edit it\nDecision key: launch.implementer-python-generator-committed",
  "decision": "launch.implementer-python-generator = exact-line: allow only the exact python3 command each Check line names, for that run only. launch.implementer-python-generator-committed = at-base: the script must be in the run's base commit",
  "rationale": "Jon chose the recommended option in an interactive question, answered 2026-12-16",
  "refs": [
    "S1119"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---

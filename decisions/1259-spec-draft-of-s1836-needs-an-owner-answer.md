---
{
  "id": 1259,
  "title": "Spec draft of S1836 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1836-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "S1836 repeats S1826: adj 1131's rationale says \"Filed as S1826\", and S1826 is retired. The five sections above are written as a no-change close, so they need redrafting if you pick option 2.\n\nI did not read the two runs' records, which are outside the worktree. The link between the run-2 flake and S1755 therefore rests on S1826's recorded reason. S1755's own notes cite a later failure, in run ork-20261211-013024-6b72e062.\n\nQuestion: S1836 repeats the retired S1826; retire it, or investigate the two runs again?\nOptions:\n1. Retire: retire S1836 as a duplicate of S1826, with no run.\n2. Investigate: you supply the failing check logs of both runs, if they still exist, and the spec is redrafted around the tests they name.\n3. Close by run: keep this no-change spec and let a run confirm the S1755 test and close the slice as refuted.\nRecommend: 1 - S1826 already settled the same evidence, and a run would spend role time without changing code.",
  "decision": "Option 1, retire: S1836 is retired as a duplicate of S1826, with no run.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16): S1836 repeats S1826, which is retired for the same evidence.",
  "refs": [
    "S1836"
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

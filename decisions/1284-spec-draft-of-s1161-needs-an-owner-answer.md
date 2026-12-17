---
{
  "id": 1284,
  "title": "Spec draft of S1161 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1161-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "S1161 has the same proposal as S1156, which is retired with the reason \"Jon 2026-12-11: won't fix; only S1187's allowlist form approved\". The reviewer's temp-dir slicer writes already exist (S527, adj 639). The sections above cover only a brief sentence with no allowlist change. If you choose option 1, discard them. If you choose option 3, Why, Files, Failing tests, Implement and Check need a redraft.\n\nQuestion: S1161 repeats the retired S1156; what should happen to it?\nOptions:\n1. retire: retire S1161 as a duplicate of S1156, with no change to ork\n2. brief-only: keep the allowlist and have the reviewer brief name the form that is already allowed, as drafted above\n3. widen: also allow new command forms, such as a sub-directory of the temp dir or a leading --root\nRecommend: 1 - you already ruled this proposal won't fix on 2026-12-11; option 2 is worth taking only if reviewers still miss the existing grant\nDecision key: launch.reviewer-temp-slicer",
  "decision": "launch.reviewer-temp-slicer = 1, retire S1161 as a duplicate of S1156 (won't fix, Jon 2026-12-11); no change to ork.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1161"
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

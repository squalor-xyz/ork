---
{
  "id": 1277,
  "title": "Spec draft of S1140 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1140-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "I recommend not running S1140 as a code slice: the reported denial is covered by S1487, as far as the code and tests show. I did not run the tests or read the slicer-go S06 spec, so I have not confirmed that its exact line passes the admission rules.\n\nQuestion: What is left for S1140 now that cited paths are granted (adj 1029)?\nOptions:\n1. Retire as delivered: S1487 covers the reported case, and grants from owner answers stay with S1138.\n2. Grant from answers: redraft to grant a path named in an owner answer during a run, taking in S1138.\n3. Project read paths: redraft to add a per-project list of read paths for run roles; adj 1240 declined such a list for spec check, draft and carve briefs.\nRecommend: 1 - the reported case is covered, and S1138 already tracks the owner-answer grant.\nDecision key: roles.answer-path-grant",
  "decision": "roles.answer-path-grant = 1, retire S1140 as delivered by S1487 (adj 1029); grants from owner answers stay with S1138.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1140"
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

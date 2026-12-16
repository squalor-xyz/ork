---
{
  "id": 1263,
  "title": "Spec draft of S2023 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2023-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: S2023: keep the recorded plan, or add CI crash diagnostics now?\nI could not read CI history (`gh run list` was denied), so I do not know whether the crash has recurred. The draft follows the plan recorded in Why. From general Go knowledge, not checked here: an ordinary Go segfault prints a panic trace, so a bare \"core dumped\" may mean GOTRACEBACK=crash adds little and the test names from -v are the better clue.\nOptions:\n1. Conditional: close if later runs are clean; add diagnostics only if the crash recurs.\n2. Diagnostics now: add -v and GOTRACEBACK=crash to CI whatever the later runs show, then close.\n3. Hold: leave S2023 out of the relay until the crash recurs or v1.5 is cut.\nRecommend: 1 - it is the plan already written in the slice and avoids a much longer CI log for a crash that may be gone.\nDecision key: ci.daemon-segfault\n\nQuestion: S2023: how many clean CI runs are enough to close it?\nThe slice says \"later CI runs\" and gives no number. This matters only for the conditional plan.\nOptions:\n1. Twenty: close after 20 completed CI runs containing S2018 with no segmentation fault.\n2. Five: close after 5 such runs.\n3. Release: close only if none has shown by the v1.5 release cut.\nRecommend: 1 - the crash hit two runs on one day, so a handful of clean runs is weak evidence.\nDecision key: ci.segfault-close-runs",
  "decision": "ci.daemon-segfault = 1, conditional: close if later runs are clean; add diagnostics only if the crash recurs. ci.segfault-close-runs = 1, twenty completed CI runs containing S2018 with no segmentation fault. No relay run before one of those two happens.",
  "rationale": "Recommended options, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16).",
  "refs": [
    "S2023"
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

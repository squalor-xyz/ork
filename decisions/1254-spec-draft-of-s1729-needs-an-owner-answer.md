---
{
  "id": 1254,
  "title": "Spec draft of S1729 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1729-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: S1729 is already answered and fixed by S1755. Close it, or run it as a verify-only slice?\nS1755 (commit 3e701f540) fixed this flake. On the current tree, the TestPullBeforeFiling tests passed with -count=30, and with -race -count=5.\nOptions:\n1. Close: close S1729 as a duplicate of S1755 and start no run.\n2. Verify: run S1729 with the sections above, which change no code.\nRecommend: 1 - a run would produce no diff, and the two test commands already passed during this draft.",
  "decision": "1, close: S1729 is closed as a duplicate of S1755; no run.",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29: \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation(s) (2026-12-16).",
  "refs": [
    "S1729"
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

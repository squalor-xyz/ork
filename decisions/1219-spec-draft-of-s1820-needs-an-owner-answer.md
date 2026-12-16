---
{
  "id": 1219,
  "title": "Spec draft of S1820 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1820-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "S1643 (done) already fixed the main report, so what S1820 should still cover is your call. The sections above cover only the tracking-file gap in the gate warning.\n\nThe batched-part check has a similar mismatch, seen in the code and not reproduced. `dirtyOutside` in `internal/engine/split.go` compares repository-relative `git status` paths with project-relative part file lists. In a subfolder project, a part could therefore fail for changing its own listed files.\n\nQuestion: What should S1820 cover now that S1643 fixed the Files-list match?\nOptions:\n1. Gate warning only: fix the tracking-file exemption as drafted and handle the part check separately.\n2. Add part check: also resolve the project prefix in the batched-part stray-file check, which needs `internal/engine/split.go` and its tests added to the spec.\n3. Retire: close S1820 as a duplicate of S1643 and leave both remaining gaps to new slices.\nRecommend: 1 - it stays within this slice's title, which is about the warning, and remains a small change.",
  "decision": "Option 1, gate warning only: fix the tracking-file exemption as drafted and handle the batched-part check separately.",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29: \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation (2026-12-16).",
  "refs": [
    "S1820"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
